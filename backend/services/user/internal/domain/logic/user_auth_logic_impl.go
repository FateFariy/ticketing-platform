package logic

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/swiftbit/ticketing-platform/pkg/auth"
	"github.com/swiftbit/ticketing-platform/pkg/auth/tokenstore"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/user/internal/error"
)

const (
	loginErrorThreshold       = 5                // 连续密码错误锁定阈值
	loginErrorWindow          = 15 * time.Minute // 错误计数窗口
	defaultTokenExpire        = 30 * time.Minute // access token 有效期默认值
	defaultRefreshTokenExpire = 168 * time.Hour  // refresh token 有效期默认值，7 天
)

// UserAuthLogicImpl 认证领域服务实现：注册、登录、刷新、登出，负责密码散列、登录错误计数与 JWT 签发校验
type UserAuthLogicImpl struct {
	repo          adapter.UserRepository
	store         adapter.LoginStateStore
	tokens        tokenstore.Store
	secret        string
	ttl           time.Duration
	refreshSecret string
	refreshTTL    time.Duration
}

// 编译期断言：实现认证角色接口
var _ UserAuthLogic = (*UserAuthLogicImpl)(nil)

// NewUserAuthLogicImpl 构造认证领域服务实现，access/refresh 有效期非正值时按默认值兜底
func NewUserAuthLogicImpl(repo adapter.UserRepository, store adapter.LoginStateStore, tokens tokenstore.Store, secret string, expire time.Duration, refreshSecret string, refreshExpire time.Duration) *UserAuthLogicImpl {
	if expire <= 0 {
		expire = defaultTokenExpire
	}
	if refreshExpire <= 0 {
		refreshExpire = defaultRefreshTokenExpire
	}
	return &UserAuthLogicImpl{
		repo:          repo,
		store:         store,
		tokens:        tokens,
		secret:        secret,
		ttl:           expire,
		refreshSecret: refreshSecret,
		refreshTTL:    refreshExpire,
	}
}

// Register 注册用户：密码以 bcrypt 散列落库，UserId 由仓储生成，手机号重复返回 ErrUserExist
func (l *UserAuthLogicImpl) Register(ctx context.Context, mobile, name, password string) (int64, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return 0, fmt.Errorf("生成密码散列（手机号 %s）: %w", mobile, err)
	}

	u := &entity.User{
		Mobile:   mobile,
		Name:     name,
		Password: string(hash),
	}
	if err = l.repo.InsertUser(ctx, u); err != nil {
		return 0, err
	}
	return u.UserId, nil
}

// Login 登录：先按错误计数判断是否锁定，再校验手机号与密码；手机号不存在与密码错误统一返回 ErrMobileOrPwdInvalid，避免泄露账号是否存在
func (l *UserAuthLogicImpl) Login(ctx context.Context, mobile, password string) (*vo.LoginResult, error) {
	cnt, err := l.store.CountLoginError(ctx, mobile)
	if err != nil {
		return nil, err
	}
	if cnt >= loginErrorThreshold {
		return nil, errorx.ErrLoginErrorTooMany
	}

	u, err := l.repo.SelectUserByMobile(ctx, mobile)
	if err != nil {
		if errors.Is(err, errorx.ErrUserNotFound) {
			return nil, errorx.ErrMobileOrPwdInvalid
		}
		return nil, err
	}

	if err = bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password)); err != nil {
		_ = l.store.IncrLoginError(ctx, mobile, loginErrorWindow)
		return nil, errorx.ErrMobileOrPwdInvalid
	}

	_ = l.store.ClearLoginError(ctx, mobile)

	access, err := auth.Issue(l.secret, u.UserId, l.ttl)
	if err != nil {
		return nil, err
	}
	refresh, err := auth.Issue(l.refreshSecret, u.UserId, l.refreshTTL)
	if err != nil {
		return nil, err
	}

	// 登录态存储的有效期由存储层按令牌自身有效期叠加鉴权容差后写入
	if err = l.tokens.SaveSession(ctx, u.UserId, access, l.ttl, refresh, l.refreshTTL); err != nil {
		return nil, err
	}
	return &vo.LoginResult{
		UserId:       u.UserId,
		Name:         u.Name,
		AvatarUrl:    u.AvatarUrl,
		AccessToken:  access,
		RefreshToken: refresh,
	}, nil
}

// Refresh 凭 refresh token 验签后原子换发 access token：refresh 令牌与登录态缓存不一致时判定无效；
// access 令牌所在 key 仍有剩余有效期时复用原值，key 已过期或缺失才写入新签发的令牌；不轮换 refresh token
func (l *UserAuthLogicImpl) Refresh(ctx context.Context, refreshToken string) (string, error) {
	claims, err := auth.VerifyToken(l.refreshSecret, refreshToken)
	if err != nil {
		return "", err
	}

	access, err := auth.Issue(l.secret, claims.UserId, l.ttl)
	if err != nil {
		return "", err
	}
	refreshed, err := l.tokens.RefreshAccess(ctx, claims.UserId, refreshToken, access, l.ttl)
	if errors.Is(err, tokenstore.ErrRefreshMismatch) {
		return "", errorx.ErrTokenInvalid
	}
	if err != nil {
		return "", err
	}
	return refreshed, nil
}

// Logout 登出：令牌按访问令牌密钥校验，校验口径与鉴权中间件一致（同一容差窗口）；
// 校验失败返回 ErrTokenInvalid、已过期返回 ErrTokenExpire；校验通过后删除该用户的 access 与 refresh 两个登录态
func (l *UserAuthLogicImpl) Logout(ctx context.Context, token string) error {
	claims, err := auth.VerifyToken(l.secret, token)
	if err != nil {
		if errors.Is(err, errorx.ErrTokenExpire) {
			return errorx.ErrTokenExpire
		}
		return errorx.ErrTokenInvalid
	}
	if err = l.tokens.RemoveSession(ctx, claims.UserId); err != nil {
		return err
	}
	return nil
}
