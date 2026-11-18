package storage

import (
	"context"
	"maps"
	"os"
	"strconv"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// Lua 脚本单测使用的 Key 与票档，独立前缀避免与其他用例互相干扰
const (
	luaKeyNoSold = "lua-test:seat:no_sold"
	luaKeyLock   = "lua-test:seat:lock"
	luaKeySold   = "lua-test:seat:sold"
	luaKeyRemain = "lua-test:ticket:remain"
	luaKeyPrice  = "lua-test:ticket:price"
	luaKeyOrder  = "lua-test:seat:order"

	luaCategoryId = "3001"
	luaPrice      = "19.90"
	luaIdentifier = "order-7"
)

// newLuaTestClient 启动 miniredis 并返回 go-redis 客户端，不依赖真实 Redis
func newLuaTestClient(t *testing.T) *redis.Client {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

// luaLoadScript 按测试工作目录（包目录）读取脚本内容
func luaLoadScript(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile("lua/" + name)
	if err != nil {
		t.Fatalf("读取脚本 %s 失败: %v", name, err)
	}
	return string(content)
}

// luaSeedHash 向指定 Hash 写入初始数据
func luaSeedHash(t *testing.T, ctx context.Context, rdb *redis.Client, key string, fields map[string]string) {
	t.Helper()
	for field, value := range fields {
		if err := rdb.HSet(ctx, key, field, value).Err(); err != nil {
			t.Fatalf("写入 %s[%s] 失败: %v", key, field, err)
		}
	}
}

// luaAssertHash 断言 Hash 内容与期望完全一致
func luaAssertHash(t *testing.T, ctx context.Context, rdb *redis.Client, key string, want map[string]string) {
	t.Helper()
	got, err := rdb.HGetAll(ctx, key).Result()
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", key, err)
	}
	if !maps.Equal(got, want) {
		t.Fatalf("%s 不符合预期\n实际: %v\n期望: %v", key, got, want)
	}
}

// luaRun 执行脚本并返回扁平结果
func luaRun(t *testing.T, ctx context.Context, rdb *redis.Client, script string, keys []string, args ...interface{}) []interface{} {
	t.Helper()
	got, err := rdb.Eval(ctx, script, keys, args...).Slice()
	if err != nil {
		t.Fatalf("执行脚本失败: %v", err)
	}
	return got
}

// luaIntAt 取出结果中的整数元素
func luaIntAt(t *testing.T, got []interface{}, index int) int64 {
	t.Helper()
	value, ok := got[index].(int64)
	if !ok {
		t.Fatalf("返回值第 %d 项应为整数，实际 %T(%v): %v", index, got[index], got[index], got)
	}
	return value
}

// luaStringAt 取出结果中的字符串元素
func luaStringAt(t *testing.T, got []interface{}, index int) string {
	t.Helper()
	value, ok := got[index].(string)
	if !ok {
		t.Fatalf("返回值第 %d 项应为字符串，实际 %T(%v): %v", index, got[index], got[index], got)
	}
	return value
}

// luaAssertSeatResult 断言 lock 脚本的 {code, seats, before, after} 四元组
func luaAssertSeatResult(t *testing.T, got []interface{}, wantCode int64, wantSeats string, wantBefore, wantAfter int64) {
	t.Helper()
	if len(got) != 4 {
		t.Fatalf("返回值长度应为 4，实际 %d: %v", len(got), got)
	}
	if code := luaIntAt(t, got, 0); code != wantCode {
		t.Fatalf("code 期望 %d，实际 %d: %v", wantCode, code, got)
	}
	if seats := luaStringAt(t, got, 1); seats != wantSeats {
		t.Fatalf("seats 期望 %q，实际 %q", wantSeats, seats)
	}
	if before := luaIntAt(t, got, 2); before != wantBefore {
		t.Fatalf("beforeRemain 期望 %d，实际 %d", wantBefore, before)
	}
	if after := luaIntAt(t, got, 3); after != wantAfter {
		t.Fatalf("afterRemain 期望 %d，实际 %d", wantAfter, after)
	}
}

// luaAssertRemainResult 断言 release/confirm 脚本的 {code, before, after} 三元组
func luaAssertRemainResult(t *testing.T, got []interface{}, wantCode, wantBefore, wantAfter int64) {
	t.Helper()
	if len(got) != 3 {
		t.Fatalf("返回值长度应为 3，实际 %d: %v", len(got), got)
	}
	if code := luaIntAt(t, got, 0); code != wantCode {
		t.Fatalf("code 期望 %d，实际 %d: %v", wantCode, code, got)
	}
	if before := luaIntAt(t, got, 1); before != wantBefore {
		t.Fatalf("beforeRemain 期望 %d，实际 %d", wantBefore, before)
	}
	if after := luaIntAt(t, got, 2); after != wantAfter {
		t.Fatalf("afterRemain 期望 %d，实际 %d", wantAfter, after)
	}
}

// TestSeatInventoryLuaInit 覆盖初始化成功、幂等跳过与座位数不一致
func TestSeatInventoryLuaInit(t *testing.T) {
	ctx := context.Background()
	script := luaLoadScript(t, "init.lua")
	keys := []string{luaKeyNoSold, luaKeyLock, luaKeySold, luaKeyRemain, luaKeyPrice}

	tests := []struct {
		name       string
		total      string
		seats      string
		seed       func(t *testing.T, ctx context.Context, rdb *redis.Client)
		wantCode   int64
		wantNoSold map[string]string
		wantRemain map[string]string
		wantPrice  map[string]string
	}{
		{
			name:     "初始化成功",
			total:    "3",
			seats:    "1001:1:1|1002:1:2|1003:2:1",
			wantCode: 0,
			wantNoSold: map[string]string{
				"1001": "1:1",
				"1002": "1:2",
				"1003": "2:1",
			},
			wantRemain: map[string]string{luaCategoryId: "3"},
			wantPrice:  map[string]string{luaCategoryId: luaPrice},
		},
		{
			name:     "已初始化幂等跳过不重置",
			total:    "3",
			seats:    "1001:1:1|1002:1:2|1003:2:1",
			wantCode: 0,
			seed: func(t *testing.T, ctx context.Context, rdb *redis.Client) {
				luaSeedHash(t, ctx, rdb, luaKeyRemain, map[string]string{luaCategoryId: "2"})
				luaSeedHash(t, ctx, rdb, luaKeyNoSold, map[string]string{"9001": "9:1"})
			},
			wantNoSold: map[string]string{"9001": "9:1"},
			wantRemain: map[string]string{luaCategoryId: "2"},
		},
		{
			name:     "座位数与总票数不一致",
			total:    "3",
			seats:    "1001:1:1|1002:1:2",
			wantCode: 3011,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rdb := newLuaTestClient(t)
			if tt.seed != nil {
				tt.seed(t, ctx, rdb)
			}

			got := luaRun(t, ctx, rdb, script, keys, luaCategoryId, tt.total, luaPrice, tt.seats)
			if len(got) != 1 {
				t.Fatalf("返回值长度应为 1，实际 %d: %v", len(got), got)
			}
			if code := luaIntAt(t, got, 0); code != tt.wantCode {
				t.Fatalf("code 期望 %d，实际 %d", tt.wantCode, code)
			}

			luaAssertHash(t, ctx, rdb, luaKeyNoSold, tt.wantNoSold)
			luaAssertHash(t, ctx, rdb, luaKeyLock, nil)
			luaAssertHash(t, ctx, rdb, luaKeySold, nil)
			luaAssertHash(t, ctx, rdb, luaKeyRemain, tt.wantRemain)
			luaAssertHash(t, ctx, rdb, luaKeyPrice, tt.wantPrice)
		})
	}
}

// TestSeatInventoryLuaLock 覆盖指定座位、自动连座与全部失败分支
func TestSeatInventoryLuaLock(t *testing.T) {
	ctx := context.Background()
	script := luaLoadScript(t, "lock.lua")
	keys := []string{luaKeyNoSold, luaKeyLock, luaKeySold, luaKeyRemain, luaKeyPrice, luaKeyOrder}

	tests := []struct {
		name         string
		seedNoSold   map[string]string
		seedLock     map[string]string
		seedSold     map[string]string
		remain       string
		remainSet    bool
		storedPrice  string
		requestPrice string
		lockType     string
		count        string
		seatIds      string

		wantCode   int64
		wantSeats  string
		wantBefore int64
		wantAfter  int64
		// wantRemain 为空时按 wantAfter 推导，用于参数错误提前返回且未读取余量的场景
		wantRemain string
		// wantNoSold/wantLock 为 nil 时表示与种子数据一致
		wantNoSold map[string]string
		wantLock   map[string]string
	}{
		{
			name:         "指定座位锁定成功",
			seedNoSold:   map[string]string{"1001": "1:1", "1002": "1:2", "1003": "2:1"},
			remain:       "3",
			remainSet:    true,
			storedPrice:  luaPrice,
			requestPrice: luaPrice,
			lockType:     "1",
			count:        "2",
			seatIds:      "1001,1002",
			wantCode:     0,
			wantSeats:    "1001:1:1|1002:1:2",
			wantBefore:   3,
			wantAfter:    1,
			wantNoSold:   map[string]string{"1003": "2:1"},
			wantLock:     map[string]string{"1001": "1:1:" + luaIdentifier, "1002": "1:2:" + luaIdentifier},
		},
		{
			name:         "座位已锁定",
			seedNoSold:   map[string]string{"1002": "1:2"},
			seedLock:     map[string]string{"1001": "1:1:order-1"},
			remain:       "2",
			remainSet:    true,
			storedPrice:  luaPrice,
			requestPrice: luaPrice,
			lockType:     "1",
			count:        "2",
			seatIds:      "1001,1002",
			wantCode:     3004,
			wantBefore:   2,
			wantAfter:    2,
		},
		{
			name:         "座位已售",
			seedNoSold:   map[string]string{"1002": "1:2"},
			seedSold:     map[string]string{"1001": "1:1:order-1"},
			remain:       "2",
			remainSet:    true,
			storedPrice:  luaPrice,
			requestPrice: luaPrice,
			lockType:     "1",
			count:        "2",
			seatIds:      "1001,1002",
			wantCode:     3005,
			wantBefore:   2,
			wantAfter:    2,
		},
		{
			name:         "座位不存在",
			seedNoSold:   map[string]string{"1001": "1:1"},
			remain:       "2",
			remainSet:    true,
			storedPrice:  luaPrice,
			requestPrice: luaPrice,
			lockType:     "1",
			count:        "2",
			seatIds:      "1001,9999",
			wantCode:     3002,
			wantBefore:   2,
			wantAfter:    2,
		},
		{
			name:         "余量不足",
			seedNoSold:   map[string]string{"1001": "1:1", "1002": "1:2"},
			remain:       "1",
			remainSet:    true,
			storedPrice:  luaPrice,
			requestPrice: luaPrice,
			lockType:     "1",
			count:        "2",
			seatIds:      "1001,1002",
			wantCode:     3003,
			wantBefore:   1,
			wantAfter:    1,
		},
		{
			name:         "价格不一致",
			seedNoSold:   map[string]string{"1001": "1:1", "1002": "1:2"},
			remain:       "3",
			remainSet:    true,
			storedPrice:  luaPrice,
			requestPrice: "20.00",
			lockType:     "1",
			count:        "2",
			seatIds:      "1001,1002",
			wantCode:     3007,
			wantBefore:   3,
			wantAfter:    3,
		},
		{
			name:         "票档未初始化",
			seedNoSold:   map[string]string{"1001": "1:1", "1002": "1:2"},
			storedPrice:  luaPrice,
			requestPrice: luaPrice,
			lockType:     "1",
			count:        "2",
			seatIds:      "1001,1002",
			wantCode:     3008,
		},
		{
			name:         "自动连座成功且同排连续",
			seedNoSold:   map[string]string{"1001": "1:1", "1002": "1:2", "1003": "1:4", "2001": "2:1"},
			remain:       "4",
			remainSet:    true,
			storedPrice:  luaPrice,
			requestPrice: luaPrice,
			lockType:     "2",
			count:        "2",
			wantCode:     0,
			wantSeats:    "1001:1:1|1002:1:2",
			wantBefore:   4,
			wantAfter:    2,
			wantNoSold:   map[string]string{"1003": "1:4", "2001": "2:1"},
			wantLock:     map[string]string{"1001": "1:1:" + luaIdentifier, "1002": "1:2:" + luaIdentifier},
		},
		{
			name:         "无相邻座位",
			seedNoSold:   map[string]string{"1001": "1:1", "1003": "1:3", "2001": "2:1"},
			remain:       "3",
			remainSet:    true,
			storedPrice:  luaPrice,
			requestPrice: luaPrice,
			lockType:     "2",
			count:        "2",
			wantCode:     3006,
			wantBefore:   3,
			wantAfter:    3,
		},
		{
			name:         "跨排座位不算相邻",
			seedNoSold:   map[string]string{"1001": "1:1", "2001": "2:2"},
			remain:       "2",
			remainSet:    true,
			storedPrice:  luaPrice,
			requestPrice: luaPrice,
			lockType:     "2",
			count:        "2",
			wantCode:     3006,
			wantBefore:   2,
			wantAfter:    2,
		},
		{
			name:         "重复座位去重后数量不符",
			seedNoSold:   map[string]string{"1001": "1:1"},
			remain:       "2",
			remainSet:    true,
			storedPrice:  luaPrice,
			requestPrice: luaPrice,
			lockType:     "1",
			count:        "2",
			seatIds:      "1001,1001",
			wantCode:     1001,
			wantBefore:   0,
			wantAfter:    0,
			wantRemain:   "2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rdb := newLuaTestClient(t)
			luaSeedHash(t, ctx, rdb, luaKeyNoSold, tt.seedNoSold)
			luaSeedHash(t, ctx, rdb, luaKeyLock, tt.seedLock)
			luaSeedHash(t, ctx, rdb, luaKeySold, tt.seedSold)
			if tt.remainSet {
				luaSeedHash(t, ctx, rdb, luaKeyRemain, map[string]string{luaCategoryId: tt.remain})
			}
			luaSeedHash(t, ctx, rdb, luaKeyPrice, map[string]string{luaCategoryId: tt.storedPrice})

			got := luaRun(t, ctx, rdb, script, keys,
				luaCategoryId, luaIdentifier, tt.lockType, tt.count, tt.seatIds, tt.requestPrice)
			luaAssertSeatResult(t, got, tt.wantCode, tt.wantSeats, tt.wantBefore, tt.wantAfter)

			wantNoSold := tt.wantNoSold
			if wantNoSold == nil {
				wantNoSold = tt.seedNoSold
			}
			wantLock := tt.wantLock
			if wantLock == nil {
				wantLock = tt.seedLock
			}
			luaAssertHash(t, ctx, rdb, luaKeyNoSold, wantNoSold)
			luaAssertHash(t, ctx, rdb, luaKeyLock, wantLock)
			luaAssertHash(t, ctx, rdb, luaKeySold, tt.seedSold)

			wantRemain := tt.wantRemain
			if wantRemain == "" {
				wantRemain = strconv.FormatInt(tt.wantAfter, 10)
			}
			remainHash := map[string]string{}
			if tt.remainSet {
				remainHash[luaCategoryId] = wantRemain
			}
			luaAssertHash(t, ctx, rdb, luaKeyRemain, remainHash)
		})
	}
}

// TestSeatInventoryLuaRelease 覆盖释放成功、重复释放、已售座位与未初始化
func TestSeatInventoryLuaRelease(t *testing.T) {
	ctx := context.Background()
	script := luaLoadScript(t, "release.lua")
	keys := []string{luaKeyNoSold, luaKeyLock, luaKeySold, luaKeyRemain, luaKeyOrder}

	tests := []struct {
		name       string
		seedNoSold map[string]string
		seedLock   map[string]string
		seedSold   map[string]string
		remain     string
		remainSet  bool
		seatIds    string

		wantCode   int64
		wantBefore int64
		wantAfter  int64
		wantNoSold map[string]string
		wantLock   map[string]string
	}{
		{
			name:       "释放锁定座位成功",
			seedNoSold: map[string]string{"1003": "2:1"},
			seedLock:   map[string]string{"1001": "1:1:order-7", "1002": "1:2:order-7"},
			remain:     "2",
			remainSet:  true,
			seatIds:    "1001,1002",
			wantCode:   0,
			wantBefore: 2,
			wantAfter:  4,
			wantNoSold: map[string]string{"1003": "2:1", "1001": "1:1", "1002": "1:2"},
			wantLock:   map[string]string{},
		},
		{
			name:       "重复释放无副作用",
			seedNoSold: map[string]string{"1001": "1:1", "1002": "1:2"},
			remain:     "4",
			remainSet:  true,
			seatIds:    "1001,1002",
			wantCode:   0,
			wantBefore: 4,
			wantAfter:  4,
		},
		{
			name:       "已售座位不被释放",
			seedSold:   map[string]string{"1001": "1:1:order-7"},
			remain:     "2",
			remainSet:  true,
			seatIds:    "1001",
			wantCode:   0,
			wantBefore: 2,
			wantAfter:  2,
		},
		{
			name:       "混合请求只迁回锁定座位",
			seedNoSold: map[string]string{"1003": "2:1"},
			seedLock:   map[string]string{"1001": "1:1:order-7"},
			seedSold:   map[string]string{"1002": "1:2:order-8"},
			remain:     "1",
			remainSet:  true,
			seatIds:    "1001,1002,1003",
			wantCode:   0,
			wantBefore: 1,
			wantAfter:  2,
			wantNoSold: map[string]string{"1003": "2:1", "1001": "1:1"},
			wantLock:   map[string]string{},
		},
		{
			name:       "票档未初始化",
			seedNoSold: map[string]string{"1001": "1:1"},
			seatIds:    "1001",
			wantCode:   3008,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rdb := newLuaTestClient(t)
			luaSeedHash(t, ctx, rdb, luaKeyNoSold, tt.seedNoSold)
			luaSeedHash(t, ctx, rdb, luaKeyLock, tt.seedLock)
			luaSeedHash(t, ctx, rdb, luaKeySold, tt.seedSold)
			if tt.remainSet {
				luaSeedHash(t, ctx, rdb, luaKeyRemain, map[string]string{luaCategoryId: tt.remain})
			}

			got := luaRun(t, ctx, rdb, script, keys, luaCategoryId, luaIdentifier, tt.seatIds)
			luaAssertRemainResult(t, got, tt.wantCode, tt.wantBefore, tt.wantAfter)

			wantNoSold := tt.wantNoSold
			if wantNoSold == nil {
				wantNoSold = tt.seedNoSold
			}
			wantLock := tt.wantLock
			if wantLock == nil {
				wantLock = tt.seedLock
			}
			luaAssertHash(t, ctx, rdb, luaKeyNoSold, wantNoSold)
			luaAssertHash(t, ctx, rdb, luaKeyLock, wantLock)
			luaAssertHash(t, ctx, rdb, luaKeySold, tt.seedSold)

			wantRemain := map[string]string{}
			if tt.remainSet {
				wantRemain[luaCategoryId] = strconv.FormatInt(tt.wantAfter, 10)
			}
			luaAssertHash(t, ctx, rdb, luaKeyRemain, wantRemain)
		})
	}
}

// TestSeatInventoryLuaRefund 覆盖退款回补成功、幂等跳过、混合请求只迁回已售座位与未初始化
func TestSeatInventoryLuaRefund(t *testing.T) {
	ctx := context.Background()
	script := luaLoadScript(t, "refund.lua")
	keys := []string{luaKeyNoSold, luaKeyLock, luaKeySold, luaKeyRemain}

	tests := []struct {
		name       string
		seedNoSold map[string]string
		seedLock   map[string]string
		seedSold   map[string]string
		remain     string
		remainSet  bool
		seatIds    string

		wantCode   int64
		wantBefore int64
		wantAfter  int64
		wantNoSold map[string]string
		wantSold   map[string]string
	}{
		{
			name:       "退款回补全部已售座位成功",
			seedNoSold: map[string]string{},
			seedSold:   map[string]string{"1001": "1:1:order-7", "1002": "1:2:order-7"},
			remain:     "0",
			remainSet:  true,
			seatIds:    "1001,1002",
			wantCode:   0,
			wantBefore: 0,
			wantAfter:  2,
			wantNoSold: map[string]string{"1001": "1:1:order-7", "1002": "1:2:order-7"},
			wantSold:   map[string]string{},
		},
		{
			name:       "幂等空操作——全部座位已不在已售池",
			seedNoSold: map[string]string{"1001": "1:1", "1002": "1:2"},
			remain:     "2",
			remainSet:  true,
			seatIds:    "1001,1002",
			wantCode:   0,
			wantBefore: 2,
			wantAfter:  2,
		},
		{
			name:       "混合请求只迁回已售座位",
			seedNoSold: map[string]string{"1003": "2:1"},
			seedLock:   map[string]string{"1004": "2:2:order-x"},
			seedSold:   map[string]string{"1001": "1:1:order-7", "1002": "1:2:order-7"},
			remain:     "1",
			remainSet:  true,
			seatIds:    "1001,1002,1003,1004",
			wantCode:   0,
			wantBefore: 1,
			wantAfter:  3,
			wantNoSold: map[string]string{"1003": "2:1", "1001": "1:1:order-7", "1002": "1:2:order-7"},
			wantSold:   map[string]string{},
		},
		{
			name:       "票档未初始化返回 3008",
			seedSold:   map[string]string{"1001": "1:1:order-7"},
			seatIds:    "1001",
			wantCode:   3008,
			wantSold:   map[string]string{"1001": "1:1:order-7"},
			wantNoSold: map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rdb := newLuaTestClient(t)
			luaSeedHash(t, ctx, rdb, luaKeyNoSold, tt.seedNoSold)
			luaSeedHash(t, ctx, rdb, luaKeyLock, tt.seedLock)
			luaSeedHash(t, ctx, rdb, luaKeySold, tt.seedSold)
			if tt.remainSet {
				luaSeedHash(t, ctx, rdb, luaKeyRemain, map[string]string{luaCategoryId: tt.remain})
			}

			got := luaRun(t, ctx, rdb, script, keys, luaCategoryId, tt.seatIds)
			luaAssertRemainResult(t, got, tt.wantCode, tt.wantBefore, tt.wantAfter)

			wantNoSold := tt.wantNoSold
			if wantNoSold == nil {
				wantNoSold = tt.seedNoSold
			}
			wantSold := tt.wantSold
			if wantSold == nil {
				wantSold = tt.seedSold
			}
			luaAssertHash(t, ctx, rdb, luaKeyNoSold, wantNoSold)
			luaAssertHash(t, ctx, rdb, luaKeyLock, tt.seedLock)
			luaAssertHash(t, ctx, rdb, luaKeySold, wantSold)

			wantRemain := map[string]string{}
			if tt.remainSet {
				wantRemain[luaCategoryId] = strconv.FormatInt(tt.wantAfter, 10)
			}
			luaAssertHash(t, ctx, rdb, luaKeyRemain, wantRemain)
		})
	}
}

// TestSeatInventoryLuaConfirm 覆盖确认成功、重复确认与未初始化
func TestSeatInventoryLuaConfirm(t *testing.T) {
	ctx := context.Background()
	script := luaLoadScript(t, "confirm.lua")
	keys := []string{luaKeyLock, luaKeySold, luaKeyRemain, luaKeyOrder}

	tests := []struct {
		name       string
		seedNoSold map[string]string
		seedLock   map[string]string
		seedSold   map[string]string
		remain     string
		remainSet  bool
		seatIds    string

		wantCode   int64
		wantBefore int64
		wantAfter  int64
		wantLock   map[string]string
		wantSold   map[string]string
	}{
		{
			name:       "确认锁定座位成功",
			seedLock:   map[string]string{"1001": "1:1:order-7", "1002": "1:2:order-7"},
			remain:     "2",
			remainSet:  true,
			seatIds:    "1001,1002",
			wantCode:   0,
			wantBefore: 2,
			wantAfter:  2,
			wantLock:   map[string]string{},
			wantSold:   map[string]string{"1001": "1:1:order-7", "1002": "1:2:order-7"},
		},
		{
			name:       "重复确认幂等",
			seedSold:   map[string]string{"1001": "1:1:order-7"},
			remain:     "2",
			remainSet:  true,
			seatIds:    "1001",
			wantCode:   0,
			wantBefore: 2,
			wantAfter:  2,
		},
		{
			name:       "可售座位不被确认",
			seedNoSold: map[string]string{"1001": "1:1"},
			remain:     "1",
			remainSet:  true,
			seatIds:    "1001",
			wantCode:   0,
			wantBefore: 1,
			wantAfter:  1,
		},
		{
			name:     "票档未初始化",
			seedLock: map[string]string{"1001": "1:1:order-7"},
			seatIds:  "1001",
			wantCode: 3008,
			wantLock: map[string]string{"1001": "1:1:order-7"},
			wantSold: map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rdb := newLuaTestClient(t)
			luaSeedHash(t, ctx, rdb, luaKeyNoSold, tt.seedNoSold)
			luaSeedHash(t, ctx, rdb, luaKeyLock, tt.seedLock)
			luaSeedHash(t, ctx, rdb, luaKeySold, tt.seedSold)
			if tt.remainSet {
				luaSeedHash(t, ctx, rdb, luaKeyRemain, map[string]string{luaCategoryId: tt.remain})
			}

			got := luaRun(t, ctx, rdb, script, keys, luaCategoryId, tt.seatIds)
			luaAssertRemainResult(t, got, tt.wantCode, tt.wantBefore, tt.wantAfter)

			wantLock := tt.wantLock
			if wantLock == nil {
				wantLock = tt.seedLock
			}
			wantSold := tt.wantSold
			if wantSold == nil {
				wantSold = tt.seedSold
			}
			luaAssertHash(t, ctx, rdb, luaKeyNoSold, tt.seedNoSold)
			luaAssertHash(t, ctx, rdb, luaKeyLock, wantLock)
			luaAssertHash(t, ctx, rdb, luaKeySold, wantSold)

			wantRemain := map[string]string{}
			if tt.remainSet {
				wantRemain[luaCategoryId] = strconv.FormatInt(tt.wantAfter, 10)
			}
			luaAssertHash(t, ctx, rdb, luaKeyRemain, wantRemain)
		})
	}
}
