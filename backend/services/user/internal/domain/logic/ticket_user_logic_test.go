package logic

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	errorx "github.com/swiftbit/ticketing-platform/services/user/internal/error"
)

// fakeTicketRepo 购票人用例的假仓储：内存记录 + 调用痕迹，用于断言业务分支而不依赖 DB。
type fakeTicketRepo struct {
	nextID int64

	inserted    []*entity.TicketUser
	insertErr   error
	insertCount int

	users     map[int64][]*entity.TicketUser
	listErr   error
	listCalls int

	deletedIDs []int64
	deleteErr  error

	deleted map[int64]bool

	countIDs   []int64
	countErr   error
	countCalls int
}

var _ adapter.UserRepository = (*fakeTicketRepo)(nil)

// newFakeTicketRepo 构造 ID 从 1000 起的假仓储，模拟仓储负责生成雪花 ID。
func newFakeTicketRepo() *fakeTicketRepo {
	return &fakeTicketRepo{nextID: 1000, users: map[int64][]*entity.TicketUser{}, deleted: map[int64]bool{}}
}

func (f *fakeTicketRepo) InsertUser(ctx context.Context, user *entity.User) error {
	return nil
}

func (f *fakeTicketRepo) SelectUserById(ctx context.Context, UserId int64) (*entity.User, error) {
	return nil, nil
}

func (f *fakeTicketRepo) SelectUserByMobile(ctx context.Context, mobile string) (*entity.User, error) {
	return nil, nil
}

func (f *fakeTicketRepo) UpdateUserPasswordById(ctx context.Context, UserId int64, password string) error {
	return nil
}

func (f *fakeTicketRepo) InsertTicketUser(ctx context.Context, ticketUser *entity.TicketUser) error {
	f.insertCount++
	if f.insertErr != nil {
		return f.insertErr
	}
	if ticketUser.ID == 0 {
		f.nextID++
		ticketUser.ID = f.nextID
	}
	snapshot := *ticketUser
	f.inserted = append(f.inserted, &snapshot)
	f.users[ticketUser.UserId] = append(f.users[ticketUser.UserId], &snapshot)
	return nil
}

func (f *fakeTicketRepo) SelectTicketUsersByUserId(ctx context.Context, UserId int64) ([]*entity.TicketUser, error) {
	f.listCalls++
	if f.listErr != nil {
		return nil, f.listErr
	}
	out := make([]*entity.TicketUser, 0, len(f.users[UserId]))
	for _, ticketUser := range f.users[UserId] {
		if f.deleted[ticketUser.ID] {
			continue
		}
		out = append(out, ticketUser)
	}
	if len(out) == 0 {
		// 模拟 GORM 查询无记录时的 nil 返回，交由逻辑层归一化。
		return nil, nil
	}
	return out, nil
}

func (f *fakeTicketRepo) DeleteTicketUserById(ctx context.Context, UserId, TicketUserId int64) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	// 归属条件由仓储强制：只在该用户名下的记录中查找，找不到即视为不存在
	for _, ticketUser := range f.users[UserId] {
		if ticketUser.ID == TicketUserId && !f.deleted[TicketUserId] {
			f.deleted[TicketUserId] = true
			f.deletedIDs = append(f.deletedIDs, TicketUserId)
			return nil
		}
	}
	return errorx.ErrTicketUserNotFound
}

func (f *fakeTicketRepo) CountValidTicketUserByIds(ctx context.Context, UserId int64, TicketUserIds []int64) (int64, error) {
	f.countCalls++
	f.countIDs = append([]int64(nil), TicketUserIds...)
	if f.countErr != nil {
		return 0, f.countErr
	}
	valid := make(map[int64]struct{}, len(f.users[UserId]))
	for _, ticketUser := range f.users[UserId] {
		if !f.deleted[ticketUser.ID] {
			valid[ticketUser.ID] = struct{}{}
		}
	}
	var count int64
	for id := range valid {
		if slices.Contains(TicketUserIds, id) {
			count++
		}
	}
	return count, nil
}

// seed 预置某用户名下的购票人记录；deleted 为 true 表示该记录已被软删除。
func (f *fakeTicketRepo) seed(UserId, id int64, deleted bool) {
	f.users[UserId] = append(f.users[UserId], &entity.TicketUser{
		ID: id, UserId: UserId, RelName: "购票人", IdType: entity.IdTypeIDCard,
		IdNumber: "110101199001011234",
	})
	if deleted {
		f.deleted[id] = true
	}
}

func TestTicketUser_Add_Success(t *testing.T) {
	repo := newFakeTicketRepo()
	instance := NewTicketUserLogicImpl(repo)

	id, err := instance.Add(context.Background(), &entity.TicketUser{
		UserId: 7, RelName: "张三", IdType: entity.IdTypeIDCard, IdNumber: "110101199001011234",
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if id == 0 {
		t.Fatal("id = 0, want 非零购票人 ID")
	}
	if len(repo.inserted) != 1 {
		t.Fatalf("inserted = %d, want 1", len(repo.inserted))
	}
	got := repo.inserted[0]
	if got.ID != id {
		t.Errorf("ID = %d, want %d", got.ID, id)
	}
	if got.UserId != 7 {
		t.Errorf("UserId = %d, want 7", got.UserId)
	}
	if got.RelName != "张三" || got.IdType != entity.IdTypeIDCard || got.IdNumber != "110101199001011234" {
		t.Errorf("记录字段不符: %+v", got)
	}
}

func TestTicketUser_List_OnlyOwn(t *testing.T) {
	repo := newFakeTicketRepo()
	repo.seed(1, 11, false)
	repo.seed(1, 12, true)
	repo.seed(9, 91, false)
	instance := NewTicketUserLogicImpl(repo)

	list, err := instance.List(context.Background(), 1)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("len = %d, want 1", len(list))
	}
	if list[0].ID != 11 || list[0].UserId != 1 {
		t.Errorf("记录 = %+v, want ID=11 UserId=1", list[0])
	}
}

func TestTicketUser_Delete_NotFound(t *testing.T) {
	repo := newFakeTicketRepo()
	instance := NewTicketUserLogicImpl(repo)

	err := instance.Delete(context.Background(), 1, 404)
	if !errors.Is(err, errorx.ErrTicketUserNotFound) {
		t.Fatalf("err = %v, want ErrTicketUserNotFound", err)
	}
}

// TestTicketUser_Delete_OthersTicketUser 验证用户 A 删除属于用户 B 的购票人返回 2009，且 B 的记录保持有效
func TestTicketUser_Delete_OthersTicketUser(t *testing.T) {
	repo := newFakeTicketRepo()
	repo.seed(2, 21, false)
	instance := NewTicketUserLogicImpl(repo)

	err := instance.Delete(context.Background(), 1, 21)
	if !errors.Is(err, errorx.ErrTicketUserNotFound) {
		t.Fatalf("err = %v, want ErrTicketUserNotFound", err)
	}
	if repo.deleted[21] {
		t.Fatal("用户 B 的购票人不应被删除")
	}
	if len(repo.deletedIDs) != 0 {
		t.Fatalf("deletedIDs = %v, want 空", repo.deletedIDs)
	}
}

// TestTicketUser_Delete_OwnTicketUser 验证用户只能删除本人购票人，删除后记录标记为已删除
func TestTicketUser_Delete_OwnTicketUser(t *testing.T) {
	repo := newFakeTicketRepo()
	repo.seed(1, 11, false)
	instance := NewTicketUserLogicImpl(repo)

	if err := instance.Delete(context.Background(), 1, 11); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if !slices.Equal(repo.deletedIDs, []int64{11}) {
		t.Fatalf("deletedIDs = %v, want [11]", repo.deletedIDs)
	}
}

func TestTicketUser_Verify_AllValid(t *testing.T) {
	repo := newFakeTicketRepo()
	repo.seed(1, 5, false)
	repo.seed(1, 6, false)
	instance := NewTicketUserLogicImpl(repo)

	err := instance.VerifyTicketUser(context.Background(), 1, []int64{5, 6})
	if err != nil {
		t.Fatalf("VerifyTicketUser: %v", err)
	}
	if repo.countCalls != 1 {
		t.Errorf("countCalls = %d, want 1", repo.countCalls)
	}
	if !slices.Equal(repo.countIDs, []int64{5, 6}) {
		t.Errorf("countIDs = %v, want [5 6]", repo.countIDs)
	}
}

func TestTicketUser_Verify_CountMismatch(t *testing.T) {
	repo := newFakeTicketRepo()
	repo.seed(1, 5, false)
	instance := NewTicketUserLogicImpl(repo)

	// 9 不属于用户 1，统计数 1 != 2，说明存在无效购票人。
	err := instance.VerifyTicketUser(context.Background(), 1, []int64{5, 9})
	if !errors.Is(err, errorx.ErrTicketUserNotFound) {
		t.Fatalf("err = %v, want ErrTicketUserNotFound", err)
	}
}

func TestTicketUser_Verify_DuplicateIds(t *testing.T) {
	repo := newFakeTicketRepo()
	repo.seed(1, 5, false)
	instance := NewTicketUserLogicImpl(repo)

	err := instance.VerifyTicketUser(context.Background(), 1, []int64{5, 5})
	if err != nil {
		t.Fatalf("VerifyTicketUser: %v", err)
	}
	if !slices.Equal(repo.countIDs, []int64{5}) {
		t.Errorf("countIDs = %v, want [5]（应先去重）", repo.countIDs)
	}
}
