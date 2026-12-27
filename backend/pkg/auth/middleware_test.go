package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testSecret  = "test-auth-secret"  // 校验端密钥
	otherSecret = "other-auth-secret" // 非校验端密钥，用于构造错签令牌
	testUserId  = int64(1001)         // 有效令牌中的用户标识
	invalidCode = 1004                // 令牌无效错误码
	expireCode  = 1005                // 令牌过期错误码
	successCode = 0                   // 通过校验
)

// signToken 以指定算法与密钥签发测试令牌
func signToken(t *testing.T, method jwt.SigningMethod, key any, claims *Claims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatalf("签发测试令牌失败: %v", err)
	}
	return token
}

// claimsExpireAt 构造过期时间为 expireAt 的载荷
func claimsExpireAt(userId int64, expireAt time.Time) *Claims {
	return &Claims{
		UserId: userId,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(expireAt.Add(-time.Hour)),
			ExpiresAt: jwt.NewNumericDate(expireAt),
		},
	}
}

func TestMiddleware(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name       string // 用例名
		header     string // Authorization 头，空串表示不携带
		wantCode   int    // 期望信封错误码，0 表示通过
		wantUserId int64  // 期望写入上下文的用户标识
	}{
		{
			name:       "有效令牌通过",
			header:     "Bearer " + signToken(t, jwt.SigningMethodHS256, []byte(testSecret), claimsExpireAt(testUserId, now.Add(time.Hour))),
			wantCode:   successCode,
			wantUserId: testUserId,
		},
		{
			name:     "缺失 Authorization 头",
			header:   "",
			wantCode: invalidCode,
		},
		{
			name:     "非 Bearer 方案",
			header:   "Basic dXNlcjpwYXNz",
			wantCode: invalidCode,
		},
		{
			name:     "Bearer 后为空",
			header:   "Bearer   ",
			wantCode: invalidCode,
		},
		{
			name:     "令牌乱码",
			header:   "Bearer not-a-jwt",
			wantCode: invalidCode,
		},
		{
			name:     "非本服务密钥签名",
			header:   "Bearer " + signToken(t, jwt.SigningMethodHS256, []byte(otherSecret), claimsExpireAt(testUserId, now.Add(time.Hour))),
			wantCode: invalidCode,
		},
		{
			name:     "令牌已过期",
			header:   "Bearer " + signToken(t, jwt.SigningMethodHS256, []byte(testSecret), claimsExpireAt(testUserId, now.Add(-2*time.Minute))),
			wantCode: expireCode,
		},
		{
			name: "非 HS256 算法",
			header: "Bearer " + signToken(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType,
				claimsExpireAt(testUserId, now.Add(time.Hour))),
			wantCode: invalidCode,
		},
		{
			name: "缺少过期时间",
			header: "Bearer " + signToken(t, jwt.SigningMethodHS256, []byte(testSecret), &Claims{
				UserId:           testUserId,
				RegisteredClaims: jwt.RegisteredClaims{IssuedAt: jwt.NewNumericDate(now)},
			}),
			wantCode: invalidCode,
		},
		{
			name:     "用户标识为零",
			header:   "Bearer " + signToken(t, jwt.SigningMethodHS256, []byte(testSecret), claimsExpireAt(0, now.Add(time.Hour))),
			wantCode: invalidCode,
		},
		{
			name: "容差内的时钟偏移仍有效",
			header: "Bearer " + signToken(t, jwt.SigningMethodHS256, []byte(testSecret),
				claimsExpireAt(testUserId, now.Add(-10*time.Second))),
			wantCode:   successCode,
			wantUserId: testUserId,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				handlerCalled bool
				gotUserId     int64
			)
			next := func(w http.ResponseWriter, r *http.Request) {
				handlerCalled = true
				gotUserId, _ = UserIdFrom(r.Context())
				w.WriteHeader(http.StatusOK)
			}

			req := httptest.NewRequest(http.MethodGet, "/api/v1/order/list", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()
			Middleware(testSecret)(next)(rec, req)

			if tt.wantCode == successCode {
				if !handlerCalled {
					t.Fatalf("有效令牌未进入业务处理器，响应体: %s", rec.Body.String())
				}
				if gotUserId != tt.wantUserId {
					t.Fatalf("上下文用户标识 = %d，期望 %d", gotUserId, tt.wantUserId)
				}
				return
			}

			if handlerCalled {
				t.Fatalf("鉴权失败仍进入业务处理器")
			}
			var body struct {
				Code int `json:"code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("解析响应体失败: %v，响应体: %s", err, rec.Body.String())
			}
			if body.Code != tt.wantCode {
				t.Fatalf("错误码 = %d，期望 %d", body.Code, tt.wantCode)
			}
		})
	}
}

// fakeTokenValidator 记录调用并按预设用户标识与令牌判定校验结果
type fakeTokenValidator struct {
	called   bool            // 是否被调用过
	userId   int64           // 期望的用户标识
	token    string          // 期望的令牌
	mismatch bool            // 是否模拟校验不通过
	gotCtx   context.Context // 捕获传入的上下文
}

// 编译期断言：实现 TokenValidator 端口
var _ TokenValidator = (*fakeTokenValidator)(nil)

// Validate 记录调用参数并按预设返回校验结果
func (f *fakeTokenValidator) Validate(ctx context.Context, userId int64, token string) error {
	f.called = true
	f.gotCtx = ctx
	if f.mismatch || userId != f.userId || token != f.token {
		return errors.New("登录态不一致")
	}
	return nil
}

func TestMiddlewareTokenValidator(t *testing.T) {
	now := time.Now()
	token := signToken(t, jwt.SigningMethodHS256, []byte(testSecret), claimsExpireAt(testUserId, now.Add(time.Hour)))

	t.Run("未注入校验器时不查询存储", func(t *testing.T) {
		called := false
		next := func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/order/list", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		Middleware(testSecret)(next)(rec, req)
		if !called {
			t.Fatalf("未注入校验器时有效令牌未进入业务处理器")
		}
	})

	t.Run("令牌一致时放行并传入请求上下文", func(t *testing.T) {
		v := &fakeTokenValidator{userId: testUserId, token: token}
		called := false
		next := func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/order/list", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		Middleware(testSecret, WithTokenValidator(v))(next)(rec, req)
		if !called {
			t.Fatalf("令牌一致时未进入业务处理器，响应体: %s", rec.Body.String())
		}
		if !v.called {
			t.Fatalf("令牌一致时未调用校验器")
		}
		if v.gotCtx == nil {
			t.Fatalf("校验器未收到请求上下文")
		}
	})

	for _, tt := range []struct {
		name      string
		validator *fakeTokenValidator
	}{
		{name: "令牌不一致被拒", validator: &fakeTokenValidator{userId: testUserId, token: token, mismatch: true}},
		{name: "用户标识不一致被拒", validator: &fakeTokenValidator{userId: 9999, token: token}},
		{name: "令牌原文不一致被拒", validator: &fakeTokenValidator{userId: testUserId, token: "other-token"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			next := func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusOK)
			}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/order/list", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			Middleware(testSecret, WithTokenValidator(tt.validator))(next)(rec, req)
			if called {
				t.Fatalf("校验不通过仍进入业务处理器")
			}
			var body struct {
				Code int `json:"code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("解析响应体失败: %v，响应体: %s", err, rec.Body.String())
			}
			if body.Code != invalidCode {
				t.Fatalf("错误码 = %d，期望 %d", body.Code, invalidCode)
			}
		})
	}
}

func TestValidateSecret(t *testing.T) {
	tests := []struct {
		name    string // 用例名
		secret  string // 待校验密钥
		wantErr bool   // 是否期望报错
	}{
		{name: "合法密钥", secret: testSecret},
		{name: "空密钥", secret: "", wantErr: true},
		{name: "仅空白字符", secret: "    ", wantErr: true},
		{name: "长度不足", secret: "short", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateSecret(tt.secret); (err != nil) != tt.wantErr {
				t.Fatalf("ValidateSecret(%q) err = %v，期望报错 = %v", tt.secret, err, tt.wantErr)
			}
		})
	}
}
