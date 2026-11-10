package logic

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/entity"
)

// fakeWishlistRepo 内存仓储：模拟复合主键去重、按用户隔离与物理删除的幂等语义
type fakeWishlistRepo struct {
	rows       map[int64][]*entity.Wishlist
	insertHits map[string]int
	listUser   int64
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

func (f *fakeWishlistRepo) ListWishlistByUserId(ctx context.Context, userId int64, limit int) ([]*entity.Wishlist, error) {
	f.listUser = userId
	if len(f.rows[userId]) == 0 {
		return nil, nil
	}
	return slices.Clone(f.rows[userId]), nil
}

func (f *fakeWishlistRepo) DeleteWishlist(ctx context.Context, wishlist *entity.Wishlist) error {
	f.rows[wishlist.UserId] = slices.DeleteFunc(f.rows[wishlist.UserId], func(row *entity.Wishlist) bool {
		return row.ProgramId == wishlist.ProgramId
	})
	return nil
}

func TestWishlist_Add_Idempotent(t *testing.T) {
	repo := newFakeWishlistRepo()
	instance := NewWishlistLogicImpl(repo)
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
	instance := NewWishlistLogicImpl(repo)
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

func TestWishlist_List_OnlyOwn(t *testing.T) {
	repo := newFakeWishlistRepo()
	instance := NewWishlistLogicImpl(repo)
	ctx := context.Background()

	for _, w := range []*entity.Wishlist{
		{UserId: 1, ProgramId: 11},
		{UserId: 1, ProgramId: 12},
		{UserId: 2, ProgramId: 21},
	} {
		if err := instance.AddWishlist(ctx, w); err != nil {
			t.Fatalf("添加收藏: %v", err)
		}
	}

	list, err := instance.ListWishlist(ctx, 1, 0)
	if err != nil {
		t.Fatalf("ListWishlist: %v", err)
	}
	if repo.listUser != 1 {
		t.Fatalf("仓储收到的 userId = %d, 期望 1", repo.listUser)
	}
	ids := make([]int64, 0, len(list))
	for _, w := range list {
		ids = append(ids, w.ProgramId)
	}
	if !slices.Equal(ids, []int64{11, 12}) {
		t.Fatalf("清单 = %v, 期望 [11 12]", ids)
	}
}

func TestWishlist_List_Empty(t *testing.T) {
	repo := newFakeWishlistRepo()
	instance := NewWishlistLogicImpl(repo)

	list, err := instance.ListWishlist(context.Background(), 7, 0)
	if err != nil {
		t.Fatalf("ListWishlist: %v", err)
	}
	if list == nil {
		t.Fatal("空结果应为非 nil 空切片")
	}
	if len(list) != 0 {
		t.Fatalf("空结果长度 = %d, 期望 0", len(list))
	}
}
