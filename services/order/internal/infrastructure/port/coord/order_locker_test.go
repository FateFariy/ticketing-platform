package coord

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis/goredis/v9"
	"github.com/redis/go-redis/v9"
)

func newTestRedis(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb, mr
}

// TestOrderLocker 覆盖加锁成功、重复加锁失败、非持有者释放被忽略、释放后可再加锁
func TestOrderLocker(t *testing.T) {
	rdb, _ := newTestRedis(t)
	locker := NewOrderLocker(rdb)
	ctx := context.Background()
	const key = "lock:order:1001"

	lock, ok, err := locker.TryLock(ctx, key, time.Second)
	if err != nil || !ok {
		t.Fatalf("首次加锁应成功，got=%v err=%v", ok, err)
	}
	if _, ok, err = locker.TryLock(ctx, key, time.Second); err != nil || ok {
		t.Fatalf("重复加锁应失败，got=%v err=%v", ok, err)
	}

	// 模拟另一持有者以不同归属值释放，不应影响当前持有者
	other := redsync.New(goredis.NewPool(rdb)).NewMutex(key, redsync.WithValue("other-owner"))
	if released, _ := other.UnlockContext(ctx); released {
		t.Fatalf("非持有者释放不应成功")
	}
	if n := rdb.Exists(ctx, key).Val(); n != 1 {
		t.Errorf("非持有者释放后锁不应消失，exists=%d", n)
	}

	if err = lock.Unlock(ctx); err != nil {
		t.Fatalf("释放锁失败: %v", err)
	}
	if _, ok, err = locker.TryLock(ctx, key, time.Second); err != nil || !ok {
		t.Errorf("释放后应可再加锁，got=%v err=%v", ok, err)
	}
}

// TestOrderLockerTTL 锁到期后自动释放
func TestOrderLockerTTL(t *testing.T) {
	rdb, mr := newTestRedis(t)
	locker := NewOrderLocker(rdb)
	ctx := context.Background()
	if _, ok, err := locker.TryLock(ctx, "lock:order:1002", time.Second); err != nil || !ok {
		t.Fatalf("加锁失败: %v", err)
	}
	mr.FastForward(2 * time.Second)
	lock, ok, err := locker.TryLock(ctx, "lock:order:1002", time.Second)
	if err != nil || !ok {
		t.Errorf("TTL 到期后应可再次加锁，got=%v err=%v", ok, err)
	} else if err := lock.Unlock(ctx); err != nil {
		t.Errorf("释放锁失败: %v", err)
	}
}

// TestOrderLockerUnlockExpired 锁过期后释放应静默返回 nil
func TestOrderLockerUnlockExpired(t *testing.T) {
	rdb, mr := newTestRedis(t)
	locker := NewOrderLocker(rdb)
	ctx := context.Background()
	lock, ok, err := locker.TryLock(ctx, "lock:order:1003", time.Second)
	if err != nil || !ok {
		t.Fatalf("加锁失败: %v", err)
	}
	mr.FastForward(2 * time.Second)
	if err := lock.Unlock(ctx); err != nil {
		t.Errorf("锁过期后释放不应报错，got=%v", err)
	}
}
