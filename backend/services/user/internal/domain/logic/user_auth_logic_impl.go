package logic

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/user/internal/error"
)

const (
	loginErrorThreshold = 5                  // 连续密码错误锁定阈值
	loginErrorWindow    = 15 * time.Minute   // 错误计数窗口
	defaultTokenExpire  = 1800 * time.Second // token 有效期默认值
)

// UserAuthLogicImpl 认证领域服务实现：注册、登录、登出，负责密码散列、登录错误计数与 JWT 签发校验
type UserAuthLogicImpl struct {
	repo   adapter.UserRepository
	store  adapter.LoginStateStore
	secret string
	ttl    time.Duration
}

// userClaims JWT 载荷：用户 ID 与标准签发/过期时间
type userClaims struct {
	UserId int64 `json:"userId"` // 用户 ID
	jwt.RegisteredClaims
}

// 编译期断言：实现认证角色接口
var _ UserAuthLogic = (*UserAuthLogicImpl)(nil)

// NewUserAuthLogicImpl 构造认证领域服务实现，token 有效期非正值时按 1800 秒兜底
func NewUserAuthLogicImpl(repo adapter.UserRepository, store adapter.LoginStateStore, secret string, expire time.Duration) *UserAuthLogicImpl {
	if expire <= 0 {
		expire = defaultTokenExpire
	}
	return &UserAuthLogicImpl{repo: repo, store: store, secret: secret, ttl: expire}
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
		if errors.Is(err, errorx.ErrUserExist) {
			return 0, errorx.ErrUserExist
		}
		return 0, fmt.Errorf("注册用户 %s: %w", mobile, err)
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
		return nil, fmt.Errorf("登录查询用户 %s: %w", mobile, err)
	}

	if err = bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password)); err != nil {
		_ = l.store.IncrLoginError(ctx, mobile, loginErrorWindow)
		return nil, errorx.ErrMobileOrPwdInvalid
	}

	_ = l.store.ClearLoginError(ctx, mobile)

	now := time.Now()
	claims := userClaims{
		UserId: u.UserId,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(l.ttl)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(l.secret))
	if err != nil {
		return nil, fmt.Errorf("签发用户 %d token: %w", u.UserId, err)
	}

	if err = l.store.SaveLoginToken(ctx, u.UserId, token, l.ttl); err != nil {
		return nil, err
	}
	return &vo.LoginResult{UserId: u.UserId, Token: token}, nil
}

// Logout 登出：仅接受 HS256 签名；解析失败返回 ErrTokenInvalid，已过期返回 ErrTokenExpire；校验通过后删除该用户的登录态
func (l *UserAuthLogicImpl) Logout(ctx context.Context, token string) error {
	claims := &userClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, errorx.ErrTokenInvalid
		}
		return []byte(l.secret), nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return errorx.ErrTokenExpire
		}
		return errorx.ErrTokenInvalid
	}
	if !parsed.Valid || claims.UserId <= 0 {
		return errorx.ErrTokenInvalid
	}
	return l.store.RemoveLoginToken(ctx, claims.UserId)
}
