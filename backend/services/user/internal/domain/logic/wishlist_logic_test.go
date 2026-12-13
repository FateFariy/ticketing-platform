package logic

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/vo"
)

// fakeWishlistRepo 内存仓储：模拟复合主键去重、按用户隔离与物理删除的幂等语义，
// 记录分页入参供断言透传，分页切片本身由真实仓储的 sqlmock 单测覆盖
type fakeWishlistRepo struct {
	rows         map[int64][]*entity.Wishlist
	insertHits   map[string]int
	listUser     int64
	listPage     int
	listPageSize int
}

var _ adapter.WishlistRepository = (*fakeWishlistRepo)(nil)

func newFakeWishlistRepo() *fakeWishlistRepo {
	return &fakeWishlistRepo{
		rows:       map[int64][]*entity.Wishlist{},
		insertHits: map[string]int{},
	}
}

func wishKey(userId, programId int64) string {
	return strconv.FormatInt(userId, 10) + ":" + strconv.FormatInt(programId, 10)
}

func (f *fakeWishlistRepo) InsertWishlist(ctx context.Context, wishlist *entity.Wishlist) error {
	f.insertHits[wishKey(wishlist.UserId, wishlist.ProgramId)]++
	if slices.ContainsFunc(f.rows[wishlist.UserId], func(row *entity.Wishlist) bool {
		return row.ProgramId == wishlist.ProgramId
	}) {
		return nil
	}
	snapshot := *wishlist
	f.rows[wishlist.UserId] = append(f.rows[wishlist.UserId], &snapshot)
	return nil
}

func (f *fakeWishlistRepo) ListWishlistByUserId(ctx context.Context, userId int64, page, pageSize int) ([]*entity.Wishlist, error) {
	f.listUser, f.listPage, f.listPageSize = userId, page, pageSize
	return slices.Clone(f.rows[userId]), nil
}

func (f *fakeWishlistRepo) CountWishlist(ctx context.Context, userId int64) (int64, error) {
	return int64(len(f.rows[userId])), nil
}

func (f *fakeWishlistRepo) DeleteWishlist(ctx context.Context, wishlist *entity.Wishlist) error {
	f.rows[wishlist.UserId] = slices.DeleteFunc(f.rows[wishlist.UserId], func(row *entity.Wishlist) bool {
		return row.ProgramId == wishlist.ProgramId
	})
	return nil
}

// fakeProgramClient 节目查询端口桩：记录调用次数与入参，按预设返回摘要或错误
type fakeProgramClient struct {
	briefs []*vo.WishlistItem
	err    error
	calls  int
	ids    []int64
}

var _ adapter.ProgramQueryClient = (*fakeProgramClient)(nil)

func (f *fakeProgramClient) ListProgramBriefs(ctx context.Context, programIds []int64) ([]*vo.WishlistItem, error) {
	f.calls++
	f.ids = programIds
	if f.err != nil {
		return nil, f.err
	}
	return f.briefs, nil
}

func TestWishlist_Add_Idempotent(t *testing.T) {
	repo := newFakeWishlistRepo()
	instance := NewWishlistLogicImpl(repo, &fakeProgramClient{})
	ctx := context.Background()

	if err := instance.AddWishlist(ctx, &entity.Wishlist{UserId: 1, ProgramId: 11}); err != nil {
		t.Fatalf("首次收藏: %v", err)
	}
	if len(repo.rows[1]) != 1 {
		t.Fatalf("首次收藏后记录数 = %d, 期望 1", len(repo.rows[1]))
	}
	if err := instance.AddWishlist(ctx, &entity.Wishlist{UserId: 1, ProgramId: 11}); err != nil {
		t.Fatalf("重复收藏: %v", err)
	}
	if len(repo.rows[1]) != 1 {
		t.Fatalf("重复收藏后记录数 = %d, 期望仍为 1", len(repo.rows[1]))
	}
	if repo.insertHits[wishKey(1, 11)] != 2 {
		t.Fatalf("插入调用次数 = %d, 期望 2", repo.insertHits[wishKey(1, 11)])
	}
}

func TestWishlist_Delete_NotExistAndOnlyOwn(t *testing.T) {
	repo := newFakeWishlistRepo()
	instance := NewWishlistLogicImpl(repo, &fakeProgramClient{})
	ctx := context.Background()

	if err := instance.DeleteWishlist(ctx, 1, 11); err != nil {
		t.Fatalf("取消不存在的收藏: %v", err)
	}
	if len(repo.rows[1]) != 0 {
		t.Fatal("取消不存在的关系不应产生记录")
	}

	for _, w := range []*entity.Wishlist{
		{UserId: 1, ProgramId: 11},
		{UserId: 2, ProgramId: 11},
	} {
		if err := instance.AddWishlist(ctx, w); err != nil {
			t.Fatalf("添加收藏: %v", err)
		}
	}
	if err := instance.DeleteWishlist(ctx, 1, 11); err != nil {
		t.Fatalf("取消收藏: %v", err)
	}
	if len(repo.rows[1]) != 0 {
		t.Fatal("用户 1 的收藏应已删除")
	}
	if len(repo.rows[2]) != 1 || repo.rows[2][0].ProgramId != 11 {
		t.Fatalf("用户 2 的收藏被误删: %+v", repo.rows[2])
	}
}

// TestWishlist_List_KeepsOrderAndMarksStatus 断言按关系原顺序组装、下架与失效状态正确、失效条目摘要全空
func TestWishlist_List_KeepsOrderAndMarksStatus(t *testing.T) {
	repo := newFakeWishlistRepo()
	for _, w := range []*entity.Wishlist{
		{UserId: 1, ProgramId: 11},
		{UserId: 1, ProgramId: 12},
		{UserId: 1, ProgramId: 13},
		{UserId: 2, ProgramId: 21},
	} {
		if err := repo.InsertWishlist(context.Background(), w); err != nil {
			t.Fatalf("准备收藏关系: %v", err)
		}
	}
	// 节目端口返回顺序与入参不同，逻辑层必须按关系顺序重排
	programs := &fakeProgramClient{briefs: []*vo.WishlistItem{
		{ProgramId: 12, ShelfStatus: enum.ShelfStatusOffShelf, Title: "已下架节目", MinPrice: "88.00"},
		{ProgramId: 11, ShelfStatus: enum.ShelfStatusOnSale, Title: "在售节目", MinPrice: "19.90", Genres: []string{"音乐剧"}},
	}}
	instance := NewWishlistLogicImpl(repo, programs)

	items, total, err := instance.ListWishlist(context.Background(), 1, 1, 20)
	if err != nil {
		t.Fatalf("ListWishlist: %v", err)
	}
	if total != 3 {
		t.Errorf("总数 = %d, 期望 3", total)
	}
	if repo.listUser != 1 {
		t.Errorf("仓储收到的 userId = %d, 期望 1", repo.listUser)
	}
	if len(items) != 3 {
		t.Fatalf("条目数 = %d, 期望 3（与关系数相等）", len(items))
	}
	if got := []int64{items[0].ProgramId, items[1].ProgramId, items[2].ProgramId}; !slices.Equal(got, []int64{11, 12, 13}) {
		t.Fatalf("条目顺序 = %v, 期望 [11 12 13]", got)
	}
	if items[0].ShelfStatus != enum.ShelfStatusOnSale || items[0].Title != "在售节目" || items[0].MinPrice != "19.90" ||
		!slices.Equal(items[0].Genres, []string{"音乐剧"}) {
		t.Errorf("在售条目错误: %+v", items[0])
	}
	if items[1].ShelfStatus != enum.ShelfStatusOffShelf || items[1].Title != "已下架节目" {
		t.Errorf("下架条目错误: %+v", items[1])
	}
	invalid := items[2]
	if invalid.ProgramId != 13 || invalid.ShelfStatus != enum.ShelfStatusInvalid {
		t.Errorf("失效条目状态错误: %+v", invalid)
	}
	if invalid.Title != "" || invalid.ImageUrl != "" || invalid.City != "" || invalid.Venue != "" ||
		invalid.ShowTime != "" || invalid.MinPrice != "" || invalid.Genres == nil || len(invalid.Genres) != 0 {
		t.Errorf("失效条目摘要应为全空串且类型为空集合: %+v", invalid)
	}
	if programs.calls != 1 {
		t.Errorf("节目端口调用次数 = %d, 期望 1", programs.calls)
	}
	if !slices.Equal(programs.ids, []int64{11, 12, 13}) {
		t.Errorf("节目端口入参 = %v, 期望去重后的 [11 12 13]", programs.ids)
	}
}

// TestWishlist_List_Empty 断言无收藏时返回非 nil 空切片、总数为 0 且不调用节目端口
func TestWishlist_List_Empty(t *testing.T) {
	repo := newFakeWishlistRepo()
	programs := &fakeProgramClient{}
	instance := NewWishlistLogicImpl(repo, programs)

	items, total, err := instance.ListWishlist(context.Background(), 1, 1, 20)
	if err != nil {
		t.Fatalf("ListWishlist: %v", err)
	}
	if items == nil {
		t.Fatal("空收藏应返回非 nil 空切片")
	}
	if len(items) != 0 || total != 0 {
		t.Errorf("条目数/总数 = %d/%d, 期望 0/0", len(items), total)
	}
	if programs.calls != 0 {
		t.Errorf("空收藏不应调用节目端口，实际调用 %d 次", programs.calls)
	}
}

// TestWishlist_List_ProgramPortFailure 断言节目端口失败时整次失败且不返回条目
func TestWishlist_List_ProgramPortFailure(t *testing.T) {
	repo := newFakeWishlistRepo()
	if err := repo.InsertWishlist(context.Background(), &entity.Wishlist{UserId: 1, ProgramId: 11}); err != nil {
		t.Fatalf("准备收藏关系: %v", err)
	}
	portErr := errors.New("节目服务不可用")
	instance := NewWishlistLogicImpl(repo, &fakeProgramClient{err: portErr})

	items, total, err := instance.ListWishlist(context.Background(), 1, 1, 20)
	if !errors.Is(err, portErr) {
		t.Fatalf("期望透传节目端口错误，实际 %v", err)
	}
	if items != nil {
		t.Errorf("失败时不应返回条目: %+v", items)
	}
	if total != 0 {
		t.Errorf("失败时总数 = %d, 期望 0", total)
	}
}

// TestWishlist_List_PassesPaging 断言分页参数与总数原样透传
func TestWishlist_List_PassesPaging(t *testing.T) {
	repo := newFakeWishlistRepo()
	for i := int64(1); i <= 3; i++ {
		if err := repo.InsertWishlist(context.Background(), &entity.Wishlist{UserId: 1, ProgramId: 10 + i}); err != nil {
			t.Fatalf("准备收藏关系: %v", err)
		}
	}
	instance := NewWishlistLogicImpl(repo, &fakeProgramClient{})

	_, total, err := instance.ListWishlist(context.Background(), 1, 3, 7)
	if err != nil {
		t.Fatalf("ListWishlist: %v", err)
	}
	if repo.listPage != 3 || repo.listPageSize != 7 {
		t.Errorf("分页入参 = %d/%d, 期望 3/7", repo.listPage, repo.listPageSize)
	}
	if total != 3 {
		t.Errorf("总数 = %d, 期望该用户全部收藏数 3", total)
	}
}

// TestWishlist_ListProgramIds 断言只读节目 ID 查询按首屏条数取数，且不触发节目端口
func TestWishlist_ListProgramIds(t *testing.T) {
	repo := newFakeWishlistRepo()
	for i := int64(1); i <= 3; i++ {
		if err := repo.InsertWishlist(context.Background(), &entity.Wishlist{UserId: 1, ProgramId: 10 + i}); err != nil {
			t.Fatalf("准备收藏关系: %v", err)
		}
	}
	programs := &fakeProgramClient{}
	instance := NewWishlistLogicImpl(repo, programs)

	programIds, err := instance.ListWishlistProgramIds(context.Background(), 1, 3)
	if err != nil {
		t.Fatalf("ListWishlistProgramIds: %v", err)
	}
	if repo.listUser != 1 || repo.listPage != 1 || repo.listPageSize != 3 {
		t.Errorf("仓储入参 = %d/%d/%d, 期望 1/1/3", repo.listUser, repo.listPage, repo.listPageSize)
	}
	if len(programIds) != 3 || programIds[0] != 11 {
		t.Errorf("节目 ID 列表错误: %v", programIds)
	}
	if programs.calls != 0 {
		t.Errorf("只读节目 ID 查询不应调用节目端口，实际调用 %d 次", programs.calls)
	}
}
