package logic

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
	"github.com/swiftbit/ticketing-platform/pkg/auth/tokenstore"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	errorx "github.com/swiftbit/ticketing-platform/services/user/internal/error"
)

// fakeAuthRepo 认证域测试仓储：仅 InsertUser / SelectUserByMobile 承载被测逻辑所需状态
type fakeAuthRepo struct {
	insertErr    error
	insertedUser *entity.User

	userByMobile    *entity.User
	userByMobileErr error
}

var _ adapter.UserRepository = (*fakeAuthRepo)(nil)

func (f *fakeAuthRepo) InsertUser(ctx context.Context, user *entity.User) error {
	if f.insertErr != nil {
		return f.insertErr
	}
	user.UserId = 1001 // 模拟仓储生成主键
	f.insertedUser = user
	return nil
}

func (f *fakeAuthRepo) SelectUserById(ctx context.Context, UserId int64) (*entity.User, error) {
	return nil, errorx.ErrUserNotFound
}

func (f *fakeAuthRepo) SelectUserByMobile(ctx context.Context, mobile string) (*entity.User, error) {
	if f.userByMobileErr != nil {
		return nil, f.userByMobileErr
	}
	if f.userByMobile == nil {
		return nil, errorx.ErrUserNotFound
	}
	return f.userByMobile, nil
}

func (f *fakeAuthRepo) UpdateUserPasswordById(ctx context.Context, UserId int64, password string) error {
	return nil
}

func (f *fakeAuthRepo) InsertTicketUser(ctx context.Context, ticketUser *entity.TicketUser) error {
	return nil
}

func (f *fakeAuthRepo) SelectTicketUsersByUserId(ctx context.Context, UserId int64) ([]*entity.TicketUser, error) {
	return nil, nil
}

func (f *fakeAuthRepo) DeleteTicketUserById(ctx context.Context, UserId, TicketUserId int64) error {
	return nil
}

func (f *fakeAuthRepo) CountValidTicketUserByIds(ctx context.Context, UserId int64, TicketUserIds []int64) (int64, error) {
	return 0, nil
}

const authTestSecret = "test-jwt-secret"

// fakeLoginStateStore 内存登录状态端口实现：错误计数按手机号记录，
// 并模拟过期时间语义，用于在不启动 Redis 的前提下验证认证逻辑
type fakeLoginStateStore struct {
	errCounts map[string]int64
	errExpire map[string]time.Time
}

var _ adapter.LoginStateStore = (*fakeLoginStateStore)(nil)

func newFakeLoginStateStore() *fakeLoginStateStore {
	return &fakeLoginStateStore{
		errCounts: map[string]int64{},
		errExpire: map[string]time.Time{},
	}
}

func (f *fakeLoginStateStore) CountLoginError(ctx context.Context, mobile string) (int64, error) {
	if exp, ok := f.errExpire[mobile]; ok && time.Now().After(exp) {
		delete(f.errCounts, mobile)
		delete(f.errExpire, mobile)
		return 0, nil
	}
	return f.errCounts[mobile], nil
}

func (f *fakeLoginStateStore) IncrLoginError(ctx context.Context, mobile string, window time.Duration) error {
	f.errCounts[mobile]++
	if exp, ok := f.errExpire[mobile]; !ok || time.Now().After(exp) {
		f.errExpire[mobile] = time.Now().Add(window)
	}
	return nil
}

func (f *fakeLoginStateStore) ClearLoginError(ctx context.Context, mobile string) error {
	delete(f.errCounts, mobile)
	delete(f.errExpire, mobile)
	return nil
}

// fakeTokenStore 内存登录态存储实现：按用户 ID 记录双令牌，
// 并复刻「access 所在 key 仍有效即复用、失效才换发」的收敛语义；
// 有效期按存储层口径在令牌自身有效期上叠加鉴权容差
type fakeTokenStore struct {
	accessTokens   map[int64]string
	refreshTokens  map[int64]string
	lastTTL        map[int64]time.Duration
	lastRefreshTTL map[int64]time.Duration
}

var _ tokenstore.Store = (*fakeTokenStore)(nil)

func newFakeTokenStore() *fakeTokenStore {
	return &fakeTokenStore{
		accessTokens:   map[int64]string{},
		refreshTokens:  map[int64]string{},
		lastTTL:        map[int64]time.Duration{},
		lastRefreshTTL: map[int64]time.Duration{},
	}
}

func (f *fakeTokenStore) SaveSession(ctx context.Context, userId int64, accessToken string, accessTTL time.Duration, refreshToken string, refreshTTL time.Duration) error {
	f.accessTokens[userId] = accessToken
	f.refreshTokens[userId] = refreshToken
	f.lastTTL[userId] = accessTTL + auth.Leeway
	f.lastRefreshTTL[userId] = refreshTTL + auth.Leeway
	return nil
}

func (f *fakeTokenStore) RefreshAccess(ctx context.Context, userId int64, refreshToken string, newAccessToken string, accessTTL time.Duration) (string, error) {
	cached, ok := f.refreshTokens[userId]
	if !ok || cached != refreshToken {
		return "", tokenstore.ErrRefreshMismatch
	}
	if existing, ok := f.accessTokens[userId]; ok {
		return existing, nil
	}
	f.accessTokens[userId] = newAccessToken
	f.lastTTL[userId] = accessTTL + auth.Leeway
	return newAccessToken, nil
}

func (f *fakeTokenStore) GetAccess(ctx context.Context, userId int64) (string, error) {
	return f.accessTokens[userId], nil
}

func (f *fakeTokenStore) RemoveSession(ctx context.Context, userId int64) error {
	delete(f.accessTokens, userId)
	delete(f.refreshTokens, userId)
	delete(f.lastTTL, userId)
	delete(f.lastRefreshTTL, userId)
	return nil
}

// userAuthEnv 认证逻辑测试环境：内存登录状态 + 内存登录态存储 + 假仓储 + 固定 JWT 配置1
type userAuthEnv struct {
	logic  *UserAuthLogicImpl
	repo   *fakeAuthRepo
	store  *fakeLoginStateStore
	tokens *fakeTokenStore
}

const authTestRefreshSecret = "test-refresh-jwt-secret"

func newUserAuthEnv(t *testing.T, repo *fakeAuthRepo) *userAuthEnv {
	t.Helper()
	store := newFakeLoginStateStore()
	tokens := newFakeTokenStore()
	return &userAuthEnv{
		logic:  NewUserAuthLogicImpl(repo, store, tokens, authTestSecret, 1800*time.Second, authTestRefreshSecret, 168*time.Hour),
		repo:   repo,
		store:  store,
		tokens: tokens,
	}
}

// authHashPassword 生成 bcrypt 散列（与实现一致使用 DefaultCost）1
func authHashPassword(t *testing.T, plain string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("生成密码散列失败: %v", err)
	}
	return string(hash)
}

func TestUserAuthRegisterSuccess(t *testing.T) {
	const plain = "pwd-123456"
	repo := &fakeAuthRepo{}
	env := newUserAuthEnv(t, repo)

	UserId, err := env.logic.Register(context.Background(), "13800000001", "张三", plain)
	if err != nil {
		t.Fatalf("注册应成功，实际错误: %v", err)
	}
	if UserId == 0 {
		t.Fatal("注册返回的 UserId 不应为零")
	}
	if repo.insertedUser == nil {
		t.Fatal("仓储未收到用户实体")
	}
	if repo.insertedUser.Password == plain {
		t.Fatal("仓储收到的 Password 不应是明文")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repo.insertedUser.Password), []byte(plain)); err != nil {
		t.Fatalf("Password 应为合法 bcrypt 散列: %v", err)
	}
	if repo.insertedUser.Mobile != "13800000001" {
		t.Fatalf("手机号不匹配: %s", repo.insertedUser.Mobile)
	}
}

func TestUserAuthRegisterUserExist(t *testing.T) {
	repo := &fakeAuthRepo{insertErr: fmt.Errorf("插入用户 13800000001: %w", errorx.ErrUserExist)}
	env := newUserAuthEnv(t, repo)

	UserId, err := env.logic.Register(context.Background(), "13800000001", "张三", "pwd-123456")
	if !errors.Is(err, errorx.ErrUserExist) {
		t.Fatalf("手机号重复应返回 ErrUserExist，实际: %v", err)
	}
	if UserId != 0 {
		t.Fatalf("失败时 UserId 应为 0，实际: %d", UserId)
	}
}

func TestUserAuthLoginLockAfterFiveErrors(t *testing.T) {
	const mobile = "13800000002"
	repo := &fakeAuthRepo{userByMobile: &entity.User{
		UserId:   2002,
		Mobile:   mobile,
		Password: authHashPassword(t, "right-pwd"),
	}}
	env := newUserAuthEnv(t, repo)

	for i := 0; i < loginErrorThreshold; i++ {
		if _, err := env.logic.Login(context.Background(), mobile, "wrong-pwd"); !errors.Is(err, errorx.ErrMobileOrPwdInvalid) {
			t.Fatalf("第 %d 次错误密码应返回 ErrMobileOrPwdInvalid，实际: %v", i+1, err)
		}
	}

	if got := env.store.errCounts[mobile]; got != int64(loginErrorThreshold) {
		t.Fatalf("错误计数应为 %d，实际: %d", loginErrorThreshold, got)
	}

	res, err := env.logic.Login(context.Background(), mobile, "right-pwd")
	if !errors.Is(err, errorx.ErrLoginErrorTooMany) {
		t.Fatalf("达到阈值后即使密码正确也应返回 ErrLoginErrorTooMany，实际: %v", err)
	}
	if res != nil {
		t.Fatalf("锁定后不应返回登录结果，实际: %+v", res)
	}
}

func TestUserAuthLoginSuccess(t *testing.T) {
	const mobile = "13800000003"
	repo := &fakeAuthRepo{userByMobile: &entity.User{
		UserId:   2003,
		Mobile:   mobile,
		Password: authHashPassword(t, "right-pwd"),
	}}
	env := newUserAuthEnv(t, repo)

	env.store.errCounts[mobile] = 3
	env.store.errExpire[mobile] = time.Now().Add(time.Minute)

	res, err := env.logic.Login(context.Background(), mobile, "right-pwd")
	if err != nil {
		t.Fatalf("登录应成功，实际错误: %v", err)
	}
	if res.AccessToken == "" {
		t.Fatal("登录成功应返回非空 access token")
	}
	if res.RefreshToken == "" {
		t.Fatal("登录成功应返回非空 refresh token")
	}
	if res.AccessToken == res.RefreshToken {
		t.Fatal("access token 与 refresh token 不应相同")
	}
	if res.UserId != 2003 {
		t.Fatalf("返回 UserId 应为 2003，实际: %d", res.UserId)
	}
	if got := env.tokens.accessTokens[res.UserId]; got != res.AccessToken {
		t.Fatalf("access token 未写入登录状态存储，实际: %q", got)
	}
	if got := env.tokens.refreshTokens[res.UserId]; got != res.RefreshToken {
		t.Fatalf("refresh token 未写入登录状态存储，实际: %q", got)
	}
	// 登录态存储的有效期由签发方给出：令牌有效期再叠加鉴权包内的 30 秒校验容差
	if ttl := env.tokens.lastTTL[res.UserId]; ttl != 1800*time.Second+30*time.Second {
		t.Fatalf("登录态有效期应为 1800s 加 30s 容差，实际: %v", ttl)
	}
	if ttl := env.tokens.lastRefreshTTL[res.UserId]; ttl != 168*time.Hour+30*time.Second {
		t.Fatalf("refresh 登录态有效期应为 168h 加 30s 容差，实际: %v", ttl)
	}
	if _, ok := env.store.errCounts[mobile]; ok {
		t.Fatalf("登录成功后错误计数应被清除，实际仍为 %d", env.store.errCounts[mobile])
	}
}

func TestUserAuthLoginNotFoundAndWrongPwdSameError(t *testing.T) {
	const mobile = "13800000004"
	repo := &fakeAuthRepo{userByMobile: &entity.User{
		UserId:   2004,
		Mobile:   mobile,
		Password: authHashPassword(t, "right-pwd"),
	}}
	env := newUserAuthEnv(t, repo)

	_, errNotFound := env.logic.Login(context.Background(), "13900000000", "any-pwd")
	if !errors.Is(errNotFound, errorx.ErrMobileOrPwdInvalid) {
		t.Fatalf("用户不存在应返回 ErrMobileOrPwdInvalid，实际: %v", errNotFound)
	}
	_, errWrongPwd := env.logic.Login(context.Background(), mobile, "wrong-pwd")
	if !errors.Is(errWrongPwd, errorx.ErrMobileOrPwdInvalid) {
		t.Fatalf("密码错误应返回 ErrMobileOrPwdInvalid，实际: %v", errWrongPwd)
	}
	if errNotFound.Error() != errWrongPwd.Error() {
		t.Fatalf("两种失败应返回同一错误码/文案：%v vs %v", errNotFound, errWrongPwd)
	}
}

func TestUserAuthLogoutInvalidToken(t *testing.T) {
	repo := &fakeAuthRepo{}
	env := newUserAuthEnv(t, repo)
	ctx := context.Background()

	forged, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"userId": 2005,
		"exp":    time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte("wrong-secret"))
	if err != nil {
		t.Fatalf("构造伪造 token 失败: %v", err)
	}

	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"userId": 2005,
		"iat":    time.Now().Add(-2 * time.Hour).Unix(),
		"exp":    time.Now().Add(-time.Hour).Unix(),
	}).SignedString([]byte(authTestSecret))
	if err != nil {
		t.Fatalf("构造过期 token 失败: %v", err)
	}

	cases := []struct {
		name  string
		token string
		want  error
	}{
		{"非法字符串", "not-a-jwt", errorx.ErrTokenInvalid},
		{"密钥不匹配", forged, errorx.ErrTokenInvalid},
		{"已过期", expired, errorx.ErrTokenExpire},
	}
	for _, c := range cases {
		if err := env.logic.Logout(ctx, c.token); !errors.Is(err, c.want) {
			t.Fatalf("%s: 期望 %v，实际: %v", c.name, c.want, err)
		}
	}
}

func TestUserAuthLogoutValidToken(t *testing.T) {
	const mobile = "13800000006"
	repo := &fakeAuthRepo{userByMobile: &entity.User{
		UserId:   2006,
		Mobile:   mobile,
		Password: authHashPassword(t, "right-pwd"),
	}}
	env := newUserAuthEnv(t, repo)
	ctx := context.Background()

	res, err := env.logic.Login(ctx, mobile, "right-pwd")
	if err != nil {
		t.Fatalf("登录应成功，实际错误: %v", err)
	}
	if _, ok := env.tokens.accessTokens[res.UserId]; !ok {
		t.Fatal("登录态应已写入登录状态存储")
	}

	if err := env.logic.Logout(ctx, res.AccessToken); err != nil {
		t.Fatalf("登出应成功，实际错误: %v", err)
	}
	if _, ok := env.tokens.accessTokens[res.UserId]; ok {
		t.Fatal("登出后 access 登录态应被删除")
	}
	if _, ok := env.tokens.refreshTokens[res.UserId]; ok {
		t.Fatal("登出后 refresh 登录态应被删除")
	}
}

// TestUserAuthRefreshReusesValidAccess 验证 access 令牌所在 key 仍在有效期内时复用原值，并发刷新收敛到同一令牌
func TestUserAuthRefreshReusesValidAccess(t *testing.T) {
	const mobile = "13800000007"
	repo := &fakeAuthRepo{userByMobile: &entity.User{
		UserId:   2007,
		Mobile:   mobile,
		Password: authHashPassword(t, "right-pwd"),
	}}
	env := newUserAuthEnv(t, repo)
	ctx := context.Background()

	res, err := env.logic.Login(ctx, mobile, "right-pwd")
	if err != nil {
		t.Fatalf("登录应成功，实际错误: %v", err)
	}
	refreshed, err := env.logic.Refresh(ctx, res.RefreshToken)
	if err != nil {
		t.Fatalf("刷新应成功，实际错误: %v", err)
	}
	if refreshed != res.AccessToken {
		t.Fatalf("access 令牌所在 key 有效期内应复用原值，实际: %q", refreshed)
	}
	if got := env.tokens.accessTokens[res.UserId]; got != res.AccessToken {
		t.Fatalf("复用不应覆盖登录态，实际: %q", got)
	}
	if got := env.tokens.refreshTokens[res.UserId]; got != res.RefreshToken {
		t.Fatal("刷新不应轮换 refresh token")
	}
}

// TestUserAuthRefreshIssuesNewAccess 验证 access 令牌过期后换发新令牌并更新登录态
func TestUserAuthRefreshIssuesNewAccess(t *testing.T) {
	const mobile = "13800000007"
	repo := &fakeAuthRepo{userByMobile: &entity.User{
		UserId:   2007,
		Mobile:   mobile,
		Password: authHashPassword(t, "right-pwd"),
	}}
	env := newUserAuthEnv(t, repo)
	ctx := context.Background()

	res, err := env.logic.Login(ctx, mobile, "right-pwd")
	if err != nil {
		t.Fatalf("登录应成功，实际错误: %v", err)
	}
	delete(env.tokens.accessTokens, res.UserId) // 模拟 access 令牌过期后的登录态

	newAccess, err := env.logic.Refresh(ctx, res.RefreshToken)
	if err != nil {
		t.Fatalf("刷新应成功，实际错误: %v", err)
	}
	if newAccess == "" {
		t.Fatal("刷新应返回非空 access token")
	}
	// access 令牌已从登录态移除，刷新后必须重新写入，否则后续请求会被判定令牌无效
	if got := env.tokens.accessTokens[res.UserId]; got != newAccess {
		t.Fatalf("刷新后 access 登录态未写入新令牌，实际: %q", got)
	}
	if got := env.tokens.refreshTokens[res.UserId]; got != res.RefreshToken {
		t.Fatal("刷新不应轮换 refresh token")
	}

	claims := &auth.Claims{}
	_, err = jwt.ParseWithClaims(newAccess, claims, func(*jwt.Token) (any, error) {
		return []byte(authTestSecret), nil
	})
	if err != nil {
		t.Fatalf("新 access token 应可用 access 密钥验签: %v", err)
	}
	if claims.UserId != res.UserId {
		t.Fatalf("新 access token 用户标识 = %d，期望 %d", claims.UserId, res.UserId)
	}
}

func TestUserAuthRefreshRejectsInvalid(t *testing.T) {
	const mobile = "13800000008"
	repo := &fakeAuthRepo{userByMobile: &entity.User{
		UserId:   2008,
		Mobile:   mobile,
		Password: authHashPassword(t, "right-pwd"),
	}}
	env := newUserAuthEnv(t, repo)
	ctx := context.Background()

	res, err := env.logic.Login(ctx, mobile, "right-pwd")
	if err != nil {
		t.Fatalf("登录应成功，实际错误: %v", err)
	}

	forged, err := jwt.NewWithClaims(jwt.SigningMethodHS256, auth.Claims{
		UserId: res.UserId,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte("wrong-refresh-secret"))
	if err != nil {
		t.Fatalf("构造伪造 refresh token 失败: %v", err)
	}
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, auth.Claims{
		UserId: res.UserId,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		},
	}).SignedString([]byte(authTestRefreshSecret))
	if err != nil {
		t.Fatalf("构造过期 refresh token 失败: %v", err)
	}
	wrongUser, err := jwt.NewWithClaims(jwt.SigningMethodHS256, auth.Claims{
		UserId: 9999,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte(authTestRefreshSecret))
	if err != nil {
		t.Fatalf("构造他用户 refresh token 失败: %v", err)
	}

	cases := []struct {
		name  string
		token string
		want  error
	}{
		{name: "非法字符串", token: "not-a-jwt", want: errorx.ErrTokenInvalid},
		{name: "密钥不匹配", token: forged, want: errorx.ErrTokenInvalid},
		{name: "已过期", token: expired, want: errorx.ErrTokenExpire},
		{name: "缓存不存在", token: wrongUser, want: errorx.ErrTokenInvalid},
	}
	for _, c := range cases {
		got, err := env.logic.Refresh(ctx, c.token)
		if !errors.Is(err, c.want) {
			t.Fatalf("%s: 期望 %v，实际 %v", c.name, c.want, err)
		}
		if got != "" {
			t.Fatalf("%s: 失败时不应返回 access token", c.name)
		}
	}

	delete(env.tokens.refreshTokens, res.UserId)
	if _, err := env.logic.Refresh(ctx, res.RefreshToken); !errors.Is(err, errorx.ErrTokenInvalid) {
		t.Fatalf("缓存不一致应返回 ErrTokenInvalid，实际: %v", err)
	}
}
