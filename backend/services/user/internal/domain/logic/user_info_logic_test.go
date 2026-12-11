package logic

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	errorx "github.com/swiftbit/ticketing-platform/services/user/internal/error"
)

// fakeInfoRepo 用户信息逻辑测试用的假仓储；未涉及的方法返回 nil
type fakeInfoRepo struct {
	users       map[int64]*entity.User
	updateCalls int
}

func newFakeInfoRepo(users ...*entity.User) *fakeInfoRepo {
	m := make(map[int64]*entity.User, len(users))
	for _, u := range users {
		m[u.UserId] = u
	}
	return &fakeInfoRepo{users: m}
}

func (f *fakeInfoRepo) InsertUser(ctx context.Context, user *entity.User) error { return nil }

func (f *fakeInfoRepo) SelectUserById(ctx context.Context, UserId int64) (*entity.User, error) {
	u, ok := f.users[UserId]
	if !ok {
		return nil, errorx.ErrUserNotFound
	}
	return u, nil
}

func (f *fakeInfoRepo) SelectUserByMobile(ctx context.Context, mobile string) (*entity.User, error) {
	return nil, nil
}

func (f *fakeInfoRepo) UpdateUserPasswordById(ctx context.Context, UserId int64, password string) error {
	u, ok := f.users[UserId]
	if !ok {
		return errorx.ErrUserNotFound
	}
	f.updateCalls++
	u.Password = password
	return nil
}

func (f *fakeInfoRepo) InsertTicketUser(ctx context.Context, ticketUser *entity.TicketUser) error {
	return nil
}

func (f *fakeInfoRepo) SelectTicketUsersByUserId(ctx context.Context, UserId int64) ([]*entity.TicketUser, error) {
	return nil, nil
}

func (f *fakeInfoRepo) DeleteTicketUserById(ctx context.Context, UserId, TicketUserId int64) error {
	return nil
}

func (f *fakeInfoRepo) CountValidTicketUserByIds(ctx context.Context, UserId int64, TicketUserIds []int64) (int64, error) {
	return 0, nil
}

// newHashedUser 构造带指定密码散列的用户实体
func newHashedUser(t *testing.T, UserId int64, password string) *entity.User {
	t.Helper()
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("生成测试密码散列失败: %v", err)
	}
	return &entity.User{
		UserId:   UserId,
		Name:     "昵称",
		RelName:  "张三",
		Mobile:   "13800000000",
		Gender:   1,
		Password: string(hashed),
		IdNumber: "110101199001010011",
		Address:  "北京市东城区",
	}
}

// TestUserInfoGetSuccess 查询成功应返回对外信息，且关键字段与实体一致（结构体无密码字段）
func TestUserInfoGetSuccess(t *testing.T) {
	repo := newFakeInfoRepo(newHashedUser(t, 1, "old-password"))
	l := NewUserInfoLogicImpl(repo)

	got, err := l.GetUserById(context.Background(), 1)
	if err != nil {
		t.Fatalf("GetUserById 意外失败: %v", err)
	}
	if got.UserId != 1 || got.Name != "昵称" || got.RelName != "张三" ||
		got.Mobile != "13800000000" || got.Gender != 1 ||
		got.IdNumber != "110101199001010011" || got.Address != "北京市东城区" {
		t.Fatalf("UserInfo 字段裁剪结果不符: %+v", got)
	}
}

// TestUserInfoGetNotFound 用户不存在时应透传 ErrUserNotFound
func TestUserInfoGetNotFound(t *testing.T) {
	l := NewUserInfoLogicImpl(newFakeInfoRepo())

	_, err := l.GetUserById(context.Background(), 404)
	if !errors.Is(err, errorx.ErrUserNotFound) {
		t.Fatalf("期望 ErrUserNotFound，实际: %v", err)
	}
}

// TestUserInfoUpdatePasswordWrongOld 旧密码错误应返回 ErrUserPwdInvalid，且不写库
func TestUserInfoUpdatePasswordWrongOld(t *testing.T) {
	repo := newFakeInfoRepo(newHashedUser(t, 1, "old-password"))
	l := NewUserInfoLogicImpl(repo)
	before := repo.users[1].Password

	err := l.UpdatePassword(context.Background(), 1, "wrong-password", "new-password")
	if !errors.Is(err, errorx.ErrUserPwdInvalid) {
		t.Fatalf("期望 ErrUserPwdInvalid，实际: %v", err)
	}
	if repo.updateCalls != 0 {
		t.Fatalf("旧密码错误时不应写库，实际 UpdateUserPasswordById 被调用 %d 次", repo.updateCalls)
	}
	if repo.users[1].Password != before {
		t.Fatalf("旧密码错误时仓储密码被修改，原 %q 现 %q", before, repo.users[1].Password)
	}
}

// TestUserInfoUpdatePasswordSuccess 旧密码正确时仓储中密码应变为新散列，且旧散列不再可用
func TestUserInfoUpdatePasswordSuccess(t *testing.T) {
	oldHash := newHashedUser(t, 1, "old-password").Password
	repo := newFakeInfoRepo(newHashedUser(t, 1, "old-password"))
	l := NewUserInfoLogicImpl(repo)

	err := l.UpdatePassword(context.Background(), 1, "old-password", "new-password")
	if err != nil {
		t.Fatalf("UpdatePassword 意外失败: %v", err)
	}
	newHash := repo.users[1].Password
	if newHash == oldHash || newHash == "new-password" {
		t.Fatalf("仓储密码未更新为新散列: %q", newHash)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(newHash), []byte("new-password")); err != nil {
		t.Fatalf("新散列无法校验新密码: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(newHash), []byte("old-password")); err == nil {
		t.Fatalf("旧密码仍可通过新散列校验")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(oldHash), []byte("new-password")); err == nil {
		t.Fatalf("旧散列仍可通过新密码校验")
	}
}
