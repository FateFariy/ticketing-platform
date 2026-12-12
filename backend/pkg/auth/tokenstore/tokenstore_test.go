package tokenstore

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
)

// newTestStore 用 miniredis 起临时 Redis，构造 RedisStore 并注册清理
func newTestStore(t *testing.T) (*RedisStore, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewRedisStore(rdb), mr
}

// TestRedisStore_SaveSession 验证双令牌原子写入与各自有效期：写入时长在令牌自身有效期上叠加鉴权容差
func TestRedisStore_SaveSession(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()

	if err := store.SaveSession(ctx, 1001, "access-1", 30*time.Minute, "refresh-1", 168*time.Hour); err != nil {
		t.Fatalf("写入登录态失败: %v", err)
	}

	token, err := store.GetAccess(ctx, 1001)
	if err != nil {
		t.Fatalf("读取 access token 失败: %v", err)
	}
	if token != "access-1" {
		t.Fatalf("access token = %q，期望 access-1", token)
	}
	refresh, err := mr.Get(RefreshKeyPrefix + "1001")
	if err != nil {
		t.Fatalf("读取 refresh key 失败: %v", err)
	}
	if refresh != "refresh-1" {
		t.Fatalf("refresh token = %q，期望 refresh-1", refresh)
	}
	if ttl := mr.TTL(AccessKeyPrefix + "1001"); ttl != 30*time.Minute+auth.Leeway {
		t.Fatalf("access key 有效期应为 30m 加容差，实际: %v", ttl)
	}
	if ttl := mr.TTL(RefreshKeyPrefix + "1001"); ttl != 168*time.Hour+auth.Leeway {
		t.Fatalf("refresh key 有效期应为 168h 加容差，实际: %v", ttl)
	}
}

// TestRedisStore_RefreshAccessRejectsMismatch 验证 refresh 令牌缺失或不一致时拒绝换发，且不破坏现有登录态
func TestRedisStore_RefreshAccessRejectsMismatch(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	if _, err := store.RefreshAccess(ctx, 1001, "refresh-1", "access-new", time.Minute); !errors.Is(err, ErrRefreshMismatch) {
		t.Fatalf("登录态缺失时应返回 ErrRefreshMismatch，实际: %v", err)
	}

	if err := store.SaveSession(ctx, 1001, "access-1", time.Minute, "refresh-1", time.Hour); err != nil {
		t.Fatalf("写入登录态失败: %v", err)
	}
	if _, err := store.RefreshAccess(ctx, 1001, "refresh-other", "access-new", time.Minute); !errors.Is(err, ErrRefreshMismatch) {
		t.Fatalf("refresh 令牌不一致时应返回 ErrRefreshMismatch，实际: %v", err)
	}
	token, _ := store.GetAccess(ctx, 1001)
	if token != "access-1" {
		t.Fatalf("换发失败后 access token = %q，期望 access-1", token)
	}
}

// TestRedisStore_RefreshAccessReusesValidAccess 验证 access 令牌所在 key 仍在有效期内时复用原值，且不延长其有效期
func TestRedisStore_RefreshAccessReusesValidAccess(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()

	if err := store.SaveSession(ctx, 1001, "access-1", 30*time.Minute, "refresh-1", time.Hour); err != nil {
		t.Fatalf("写入登录态失败: %v", err)
	}
	token, err := store.RefreshAccess(ctx, 1001, "refresh-1", "access-new", 30*time.Minute)
	if err != nil {
		t.Fatalf("换发应成功，实际: %v", err)
	}
	if token != "access-1" {
		t.Fatalf("有效期内应复用原 access token，实际: %q", token)
	}
	stored, _ := store.GetAccess(ctx, 1001)
	if stored != "access-1" {
		t.Fatalf("复用不应覆盖登录态，实际: %q", stored)
	}
	if ttl := mr.TTL(AccessKeyPrefix + "1001"); ttl != 30*time.Minute+auth.Leeway {
		t.Fatalf("复用不应延长有效期，实际: %v", ttl)
	}
}

// TestRedisStore_RefreshAccessReusesCachedTokenInLeewayWindow 验证 access 令牌已过自身过期时间但仍在存储窗口内时复用缓存值：
// 存储有效期覆盖令牌有效期与容差之和，该窗口与令牌校验的接受窗口对齐，缓存值仍可被校验通过，换发不应签发新令牌
func TestRedisStore_RefreshAccessReusesCachedTokenInLeewayWindow(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()

	if err := store.SaveSession(ctx, 1001, "access-1", 30*time.Minute, "refresh-1", time.Hour); err != nil {
		t.Fatalf("写入登录态失败: %v", err)
	}
	// 令牌自身有效期 30m 已过，但存储有效期 30m 加 30s 容差尚未耗尽，key 仍存在
	mr.FastForward(30*time.Minute + 10*time.Second)

	if mr.Exists(AccessKeyPrefix+"1001") == false {
		t.Fatal("推进时间后 access key 应仍在容差窗口内存在")
	}
	token, err := store.RefreshAccess(ctx, 1001, "refresh-1", "access-new", 30*time.Minute)
	if err != nil {
		t.Fatalf("换发应成功，实际: %v", err)
	}
	if token != "access-1" {
		t.Fatalf("存储窗口内应复用缓存中的 access token，实际: %q", token)
	}
	stored, _ := store.GetAccess(ctx, 1001)
	if stored != "access-1" {
		t.Fatalf("复用不应覆盖登录态，实际: %q", stored)
	}
	if ttl := mr.TTL(AccessKeyPrefix + "1001"); ttl != 20*time.Second {
		t.Fatalf("复用不应延长有效期，实际: %v", ttl)
	}
}

// TestRedisStore_RefreshAccessIssuesNewWhenExpired 验证 access 令牌所在 key 的存储窗口耗尽后换发新值并写入登录态
func TestRedisStore_RefreshAccessIssuesNewWhenExpired(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()

	if err := store.SaveSession(ctx, 1001, "access-1", 30*time.Minute, "refresh-1", time.Hour); err != nil {
		t.Fatalf("写入登录态失败: %v", err)
	}
	mr.FastForward(31 * time.Minute) // access 令牌的存储有效期已耗尽，refresh 令牌仍在有效期内

	token, err := store.RefreshAccess(ctx, 1001, "refresh-1", "access-new", 30*time.Minute)
	if err != nil {
		t.Fatalf("换发应成功，实际: %v", err)
	}
	if token != "access-new" {
		t.Fatalf("access 过期后应换发新令牌，实际: %q", token)
	}
	stored, _ := store.GetAccess(ctx, 1001)
	if stored != "access-new" {
		t.Fatalf("新令牌应写入登录态，实际: %q", stored)
	}
}

// TestRedisStore_RemoveSession 验证双令牌被一并删除且重复删除不报错
func TestRedisStore_RemoveSession(t *testing.T) {
	store, mr := newTestStore(t)
	ctx := context.Background()

	if err := store.SaveSession(ctx, 1001, "access-1", time.Minute, "refresh-1", time.Hour); err != nil {
		t.Fatalf("写入登录态失败: %v", err)
	}
	if err := store.RemoveSession(ctx, 1001); err != nil {
		t.Fatalf("删除登录态失败: %v", err)
	}
	if mr.Exists(AccessKeyPrefix + "1001") {
		t.Fatal("access key 应被删除")
	}
	if mr.Exists(RefreshKeyPrefix + "1001") {
		t.Fatal("refresh key 应被删除")
	}
	if err := store.RemoveSession(ctx, 1001); err != nil {
		t.Fatalf("重复删除不应报错，实际: %v", err)
	}
}

// TestValidator 验证校验器在令牌一致、不一致与缺失时的判定
func TestValidator(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()
	validator := NewValidator(store)

	if err := validator.Validate(ctx, 4001, "access-1"); err == nil {
		t.Fatal("登录态缺失时校验应失败")
	}

	if err := store.SaveSession(ctx, 4001, "access-1", time.Minute, "refresh-1", time.Hour); err != nil {
		t.Fatalf("写入登录态失败: %v", err)
	}
	if err := validator.Validate(ctx, 4001, "access-1"); err != nil {
		t.Fatalf("令牌一致时校验应通过，实际: %v", err)
	}
	if err := validator.Validate(ctx, 4001, "other-token"); err == nil {
		t.Fatal("令牌不一致时校验应失败")
	}
	if err := validator.Validate(ctx, 4002, "access-1"); err == nil {
		t.Fatal("用户标识不匹配时校验应失败")
	}
}
