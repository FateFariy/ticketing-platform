package coord

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/order/internal/domain/model/enum"
)

// newTestRedis 构造基于 miniredis 的测试客户端，供同包用例共用
func newTestRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb, mr
}

var errRecordWrite = errors.New("投递记录写入失败")

// delayPayload 供 Push 序列化测试使用的负载
type delayPayload struct {
	OrderNo int64 `json:"orderNo"`
}

func newTestGorm(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, *string) {
	t.Helper()
	lastSQL := new(string)
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(
		func(_, actual string) error {
			*lastSQL = actual
			return nil
		})))
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}),
		&gorm.Config{SkipDefaultTransaction: true})
	if err != nil {
		t.Fatalf("构造 gorm.DB 失败: %v", err)
	}
	return db, mock, lastSQL
}

// TestDelayQueuePush 覆盖先写投递记录再 ZADD，以及重复 message_id 幂等
func TestDelayQueuePush(t *testing.T) {
	db, mock, _ := newTestGorm(t)
	rdb, _ := newTestRedis(t)
	now := time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)
	queue := NewDelayQueue(infra.NewTxManager(db), rdb, func() time.Time { return now })
	ctx := context.Background()

	for range 2 {
		mock.ExpectExec(".*").WillReturnResult(sqlmock.NewResult(1, 1))
		messageId := strconv.FormatInt(1001, 10)
		if err := queue.Push(ctx, enum.MsgTypeDelayCancel, messageId, delayPayload{OrderNo: 1001}, 15*time.Minute); err != nil {
			t.Fatalf("投递延迟任务失败: %v", err)
		}
	}
	members, err := rdb.ZRangeWithScores(ctx, delayTaskKey, 0, -1).Result()
	if err != nil {
		t.Fatalf("读取延迟队列失败: %v", err)
	}
	if len(members) != 1 || members[0].Member != "1001" {
		t.Fatalf("重复投递应只保留一个成员，实际 %v", members)
	}
	wantScore := float64(now.Add(15 * time.Minute).UnixMilli())
	if members[0].Score != wantScore {
		t.Errorf("到期时间 = %v，期望 %v", members[0].Score, wantScore)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("sqlmock 期望未满足: %v", err)
	}
}

// TestDelayQueuePushRecordFails 投递记录写失败时不写 ZSet
func TestDelayQueuePushRecordFails(t *testing.T) {
	db, mock, _ := newTestGorm(t)
	rdb, _ := newTestRedis(t)
	queue := NewDelayQueue(infra.NewTxManager(db), rdb, time.Now)
	ctx := context.Background()

	mock.ExpectExec(".*").WillReturnError(errRecordWrite)
	messageId := strconv.FormatInt(2002, 10)
	if err := queue.Push(ctx, enum.MsgTypeDelayCancel, messageId, delayPayload{OrderNo: 2002}, time.Minute); err == nil {
		t.Fatal("投递记录写失败应返回错误")
	}
	if got := rdb.ZCard(ctx, delayTaskKey).Val(); got != 0 {
		t.Errorf("投递记录失败时不应写 ZSet，实际成员数 %d", got)
	}
}
