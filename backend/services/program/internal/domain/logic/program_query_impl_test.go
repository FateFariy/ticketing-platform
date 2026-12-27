package logic

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/program/internal/error"
)

var programQueryTestNow = time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
var programQueryTestNowFn = func() time.Time { return programQueryTestNow }

type fakeProgramRepo struct {
	programs        []*entity.Program
	listPrograms    []*entity.Program
	shows           map[int64][]*entity.ShowTime
	categories      map[int64][]*entity.TicketCategory
	seats           []*entity.Seat
	seatsErr        error
	detail          *entity.Program
	detailErr       error
	searchErr       error
	searchPage      int
	searchPageSize  int
	searchNotBefore time.Time
	listIds         []int64
	programTypes    []*entity.ProgramType
	windowFrom      time.Time
	windowTo        time.Time
	windowIds       []int64
	windowErr       error
}

var _ adapter.ProgramRepository = (*fakeProgramRepo)(nil)

func (f *fakeProgramRepo) SearchPrograms(_ context.Context, q *vo.ProgramQuery) ([]*entity.Program, int64, error) {
	f.searchPage = q.Page
	f.searchPageSize = q.PageSize
	f.searchNotBefore = q.NotBefore
	return f.programs, int64(len(f.programs)), f.searchErr
}

func (f *fakeProgramRepo) ListProgramsByIds(_ context.Context, ids []int64) ([]*entity.Program, error) {
	f.listIds = ids
	return f.listPrograms, nil
}

func (f *fakeProgramRepo) SelectProgramById(_ context.Context, _ int64) (*entity.Program, error) {
	return f.detail, f.detailErr
}

func (f *fakeProgramRepo) ListShowTimesByProgramIds(_ context.Context, _ []int64) (map[int64][]*entity.ShowTime, error) {
	return f.shows, nil
}

func (f *fakeProgramRepo) ListCategoriesByProgramIds(_ context.Context, _ []int64) (map[int64][]*entity.TicketCategory, error) {
	return f.categories, nil
}

func (f *fakeProgramRepo) ListSeatsByProgramId(_ context.Context, _ int64) ([]*entity.Seat, error) {
	return f.seats, f.seatsErr
}

func (f *fakeProgramRepo) ListProgramTypes(_ context.Context) ([]*entity.ProgramType, error) {
	return f.programTypes, nil
}

func (f *fakeProgramRepo) ListProgramIdsBySaleWindow(_ context.Context, from, to time.Time) ([]int64, error) {
	f.windowFrom, f.windowTo = from, to
	return f.windowIds, f.windowErr
}

type fakeFavoriteClient struct {
	favorited bool
	err       error
	calls     int
	userId    int64
	programId int64
}

var _ adapter.FavoriteClient = (*fakeFavoriteClient)(nil)

func (f *fakeFavoriteClient) IsFavorite(_ context.Context, userId, programId int64) (bool, error) {
	f.calls++
	f.userId, f.programId = userId, programId
	return f.favorited, f.err
}

type fakeRemainStore struct {
	batch           map[int64]map[int64]int64 // programId -> categoryId -> 余量
	batchErr        error
	single          int64
	batchCalls      int
	batchProgramIds []int64
}

var _ adapter.SeatRemainStore = (*fakeRemainStore)(nil)

func (f *fakeRemainStore) Remain(_ context.Context, _, _ int64) (int64, error) {
	return f.single, nil
}

func (f *fakeRemainStore) RemainBatch(_ context.Context, programId int64, _ []int64) (map[int64]int64, error) {
	f.batchCalls++
	f.batchProgramIds = append(f.batchProgramIds, programId)
	if f.batchErr != nil {
		return nil, f.batchErr
	}
	return f.batch[programId], nil
}

func sampleProgram(id int64, listed int32) *entity.Program {
	return &entity.Program{
		ID: id, Title: "节目", Description: "简介", City: "上海", Venue: "上海大剧院",
		Genres: []string{"话剧"}, Artists: []string{"周深"}, Listed: listed,
		SaleStartTime: time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC), LimitPerUser: 2,
	}
}

func sampleShow(id, programId int64, at time.Time) *entity.ShowTime {
	return &entity.ShowTime{ID: id, ProgramId: programId, ShowTime: at}
}

func sampleCategory(id, programId, showTimeId int64, price string) *entity.TicketCategory {
	return &entity.TicketCategory{
		ID: id, ProgramId: programId, ShowTimeId: showTimeId, Name: "票档",
		Price: common.RequireFromString(price), Total: 100,
	}
}

func sampleCategories() map[int64][]*entity.TicketCategory {
	return map[int64][]*entity.TicketCategory{
		1001: {
			sampleCategory(3001, 1001, 2001, "1280.00"),
			sampleCategory(3002, 1001, 2001, "380.00"),
		},
	}
}

// sampleProgramType 构造类型节点，listed 取 0 停用、1 启用
func sampleProgramType(id, parentId int64, sort int32, listed int32) *entity.ProgramType {
	return &entity.ProgramType{ID: id, ParentId: parentId, Name: "类型", Sort: sort, Listed: listed}
}

// collectTypeIds 前序展开树的 ID，同时校验每个节点的子节点集合非 nil
func collectTypeIds(t *testing.T, nodes []*entity.ProgramType) []int64 {
	t.Helper()
	ids := []int64{}
	var walk func([]*entity.ProgramType)
	walk = func(items []*entity.ProgramType) {
		for _, item := range items {
			if item.Children == nil {
				t.Fatalf("节点 %d 的子节点集合不应为 nil", item.ID)
			}
			ids = append(ids, item.ID)
			walk(item.Children)
		}
	}
	walk(nodes)
	return ids
}

// TestSearchPrograms_Pagination 验证分页参数透传与 total 透传
func TestSearchPrograms_Pagination(t *testing.T) {
	ctx := context.Background()
	repo := &fakeProgramRepo{
		programs:   []*entity.Program{sampleProgram(1001, 1), sampleProgram(1002, 1)},
		shows:      map[int64][]*entity.ShowTime{1001: {sampleShow(2001, 1001, time.Date(2026, 7, 1, 19, 30, 0, 0, time.UTC))}, 1002: {sampleShow(2002, 1002, time.Date(2026, 7, 2, 19, 30, 0, 0, time.UTC))}},
		categories: sampleCategories(),
	}
	instance := NewProgramQueryImpl(repo, &fakeRemainStore{}, &fakeFavoriteClient{}, programQueryTestNowFn)

	got, total, err := instance.SearchPrograms(ctx, &vo.ProgramQuery{Page: 2, PageSize: 20})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("期望 2 条，实际 %d 条", len(got))
	}
	if total != 2 {
		t.Fatalf("期望 total=2，实际 %d", total)
	}
	if repo.searchPage != 2 || repo.searchPageSize != 20 {
		t.Fatalf("分页参数未透传: page=%d pageSize=%d", repo.searchPage, repo.searchPageSize)
	}
}

// TestSearchPrograms_NotBefore 验证检索注入当前时钟下界且不改写入参，批量取回与详情不受影响
func TestSearchPrograms_NotBefore(t *testing.T) {
	ctx := context.Background()
	repo := &fakeProgramRepo{
		programs: []*entity.Program{sampleProgram(1001, 1)},
		detail:   sampleProgram(1001, 1),
	}
	instance := NewProgramQueryImpl(repo, &fakeRemainStore{}, &fakeFavoriteClient{}, programQueryTestNowFn)

	q := &vo.ProgramQuery{Page: 1, PageSize: 10}
	if _, _, err := instance.SearchPrograms(ctx, q); err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if !repo.searchNotBefore.Equal(programQueryTestNow) {
		t.Fatalf("期望 NotBefore=%v，实际 %v", programQueryTestNow, repo.searchNotBefore)
	}
	if !q.NotBefore.IsZero() {
		t.Fatalf("不应改写调用方查询入参: %v", q.NotBefore)
	}

	repo.searchNotBefore = time.Time{}
	if _, err := instance.ListPrograms(ctx, []int64{1001}); err != nil {
		t.Fatalf("批量取回失败: %v", err)
	}
	if _, err := instance.GetProgramDetail(ctx, 1001, 0); err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	if !repo.searchNotBefore.IsZero() {
		t.Fatalf("批量取回与详情不应注入 NotBefore: %v", repo.searchNotBefore)
	}
}

// TestSearchPrograms_RemainSnapshot 验证按节目回填余量快照、未初始化票档为 0 且空票档节目不读余量
func TestSearchPrograms_RemainSnapshot(t *testing.T) {
	ctx := context.Background()
	repo := &fakeProgramRepo{
		programs: []*entity.Program{sampleProgram(1001, 1), sampleProgram(1002, 1)},
		categories: map[int64][]*entity.TicketCategory{
			1001: {
				sampleCategory(3002, 1001, 2001, "380.00"),
				sampleCategory(3003, 1001, 2001, "1280.00"),
			},
		},
	}
	store := &fakeRemainStore{batch: map[int64]map[int64]int64{1001: {3002: 5}}}
	instance := NewProgramQueryImpl(repo, store, &fakeFavoriteClient{}, programQueryTestNowFn)

	got, _, err := instance.SearchPrograms(ctx, &vo.ProgramQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("期望 2 条，实际 %d 条", len(got))
	}
	if len(got[0].Categories) != 2 || got[0].Categories[0].ID != 3002 {
		t.Fatalf("票档未按价格升序组装: %+v", got[0].Categories)
	}
	if got[0].Remains[3002] != 5 {
		t.Fatalf("票档 3002 余量未透传: %+v", got[0].Remains)
	}
	if got[0].Remains[3003] != 0 {
		t.Fatalf("未初始化票档应为 0，实际 %d", got[0].Remains[3003])
	}
	if len(got[1].Remains) != 0 {
		t.Fatalf("空票档节目不应回填余量: %+v", got[1].Remains)
	}
	if store.batchCalls != 1 || len(store.batchProgramIds) != 1 || store.batchProgramIds[0] != 1001 {
		t.Fatalf("余量存储调用不符合预期: %d 次 %v", store.batchCalls, store.batchProgramIds)
	}
}

// TestRemainSnapshot_UninitializedToZero 验证存储层未初始化哨兵 -1 在出口归一为 0，检索与详情共用同一口径
func TestRemainSnapshot_UninitializedToZero(t *testing.T) {
	ctx := context.Background()
	repo := &fakeProgramRepo{
		programs:   []*entity.Program{sampleProgram(1001, 1)},
		detail:     sampleProgram(1001, 1),
		categories: sampleCategories(),
	}
	store := &fakeRemainStore{batch: map[int64]map[int64]int64{
		1001: {3001: -1, 3002: 3},
	}}
	instance := NewProgramQueryImpl(repo, store, &fakeFavoriteClient{}, programQueryTestNowFn)

	search, _, err := instance.SearchPrograms(ctx, &vo.ProgramQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(search) != 1 || search[0].Remains[3001] != 0 || search[0].Remains[3002] != 3 {
		t.Fatalf("检索未初始化余量应归 0: %+v", search[0].Remains)
	}

	detail, err := instance.GetProgramDetail(ctx, 1001, 0)
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	if detail.Remains[3001] != 0 || detail.Remains[3002] != 3 {
		t.Fatalf("详情未初始化余量应归 0: %+v", detail.Remains)
	}
}

// TestRemainSnapshot_NotOnSale 验证未开售节目余量非正时按票档总量归一，检索与详情共用同一口径
func TestRemainSnapshot_NotOnSale(t *testing.T) {
	ctx := context.Background()
	upcoming := sampleProgram(1001, 1)
	upcoming.SaleStartTime = programQueryTestNow.Add(24 * time.Hour)
	repo := &fakeProgramRepo{
		programs:   []*entity.Program{upcoming},
		detail:     upcoming,
		categories: sampleCategories(),
	}
	store := &fakeRemainStore{batch: map[int64]map[int64]int64{
		1001: {3001: -1, 3002: 4},
	}}
	instance := NewProgramQueryImpl(repo, store, &fakeFavoriteClient{}, programQueryTestNowFn)

	search, _, err := instance.SearchPrograms(ctx, &vo.ProgramQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	if len(search) != 1 || search[0].Remains[3001] != 100 || search[0].Remains[3002] != 4 {
		t.Fatalf("检索未开售未初始化余量应按总量归一: %+v", search[0].Remains)
	}

	detail, err := instance.GetProgramDetail(ctx, 1001, 0)
	if err != nil {
		t.Fatalf("详情失败: %v", err)
	}
	if detail.Remains[3001] != 100 || detail.Remains[3002] != 4 {
		t.Fatalf("详情未开售未初始化余量应按总量归一: %+v", detail.Remains)
	}
}

// TestSearchPrograms_RemainError 验证余量读取失败时检索返回错误而非按 0 兜底
func TestSearchPrograms_RemainError(t *testing.T) {
	repo := &fakeProgramRepo{
		programs:   []*entity.Program{sampleProgram(1001, 1)},
		categories: sampleCategories(),
	}
	remainErr := errors.New("余量存储不可用")
	instance := NewProgramQueryImpl(repo, &fakeRemainStore{batchErr: remainErr}, &fakeFavoriteClient{}, programQueryTestNowFn)

	if _, _, err := instance.SearchPrograms(context.Background(), &vo.ProgramQuery{Page: 1, PageSize: 10}); !errors.Is(err, remainErr) {
		t.Fatalf("期望返回余量错误，实际: %v", err)
	}
}

// TestListPrograms 覆盖重复 ID、乱序与不存在 ID
func TestListPrograms(t *testing.T) {
	ctx := context.Background()
	repo := &fakeProgramRepo{
		listPrograms: []*entity.Program{
			sampleProgram(1, 1), sampleProgram(2, 0), sampleProgram(3, 1),
		},
	}
	instance := NewProgramQueryImpl(repo, &fakeRemainStore{}, &fakeFavoriteClient{}, programQueryTestNowFn)

	got, err := instance.ListPrograms(ctx, []int64{3, 1, 2, 1, 999})
	if err != nil {
		t.Fatalf("批量取回失败: %v", err)
	}
	if len(got) != 3 || got[0].Program.ID != 3 || got[1].Program.ID != 1 || got[2].Program.ID != 2 {
		t.Fatalf("未按入参顺序返回: %+v", got)
	}
	if got[2].Program.Listed != 0 {
		t.Fatalf("下架节目应照常返回且 listed = 0")
	}
	if len(repo.listIds) != 4 || repo.listIds[3] != 999 {
		t.Fatalf("入参去重结果不符合预期: %v", repo.listIds)
	}
}

// TestGetProgramDetail_Assemble 验证场次时间升序、票档价格升序与余量快照
func TestGetProgramDetail_Assemble(t *testing.T) {
	earlier := time.Date(2026, 7, 1, 19, 30, 0, 0, time.UTC)
	later := time.Date(2026, 7, 2, 19, 30, 0, 0, time.UTC)
	repo := &fakeProgramRepo{
		detail: sampleProgram(1001, 1),
		shows: map[int64][]*entity.ShowTime{
			1001: {sampleShow(2002, 1001, later), sampleShow(2001, 1001, earlier)},
		},
		categories: map[int64][]*entity.TicketCategory{
			1001: {
				sampleCategory(3003, 1001, 2002, "380.00"),
				sampleCategory(3001, 1001, 2001, "1280.00"),
				sampleCategory(3002, 1001, 2001, "380.00"),
			},
		},
	}
	repo.detail.MinPrice = common.RequireFromString("380.00")
	repo.detail.MaxPrice = common.RequireFromString("1280.00")
	instance := NewProgramQueryImpl(repo, &fakeRemainStore{batch: map[int64]map[int64]int64{1001: {3002: 5}}}, &fakeFavoriteClient{}, programQueryTestNowFn)

	got, err := instance.GetProgramDetail(context.Background(), 1001, 0)
	if err != nil {
		t.Fatalf("查询详情失败: %v", err)
	}
	if got.Program.Description != "简介" {
		t.Fatalf("详情基础信息不符合预期: %+v", got)
	}
	if len(got.ShowTimes) != 2 || got.ShowTimes[0].ID != 2001 {
		t.Fatalf("场次未按时间升序: %+v", got.ShowTimes)
	}
	if len(got.Categories) != 3 || got.Categories[0].ID != 3002 ||
		got.Categories[1].ID != 3003 || got.Categories[2].ID != 3001 {
		t.Fatalf("票档未按价格与 ID 升序: %+v", got.Categories)
	}
	if got.Program.MinPrice.StringFixed(2) != "380.00" || got.Program.MaxPrice.StringFixed(2) != "1280.00" ||
		got.Remains[3002] != 5 || got.Categories[0].ShowTimeId != 2001 {
		t.Fatalf("价格区间或余量快照不符合预期: %+v", got)
	}
}

// TestGetProgramDetail_Branches 覆盖下架可见、不存在与空集合
func TestGetProgramDetail_Branches(t *testing.T) {
	ctx := context.Background()

	unlisted := &fakeProgramRepo{detail: sampleProgram(1001, 0)}
	got, err := NewProgramQueryImpl(unlisted, &fakeRemainStore{}, &fakeFavoriteClient{}, programQueryTestNowFn).GetProgramDetail(ctx, 1001, 0)
	if err != nil || got.Program.Listed != 0 {
		t.Fatalf("下架节目应可见，实际 %+v, %v", got, err)
	}

	missing := &fakeProgramRepo{detailErr: errorx.ErrProgramNotFound}
	if _, err = NewProgramQueryImpl(missing, &fakeRemainStore{}, &fakeFavoriteClient{}, programQueryTestNowFn).GetProgramDetail(ctx, 9999, 0); !errors.Is(err, errorx.ErrProgramNotFound) {
		t.Fatalf("不存在应返回 3001，实际: %v", err)
	}

	empty := &fakeProgramRepo{detail: sampleProgram(1001, 1)}
	got, err = NewProgramQueryImpl(empty, &fakeRemainStore{}, &fakeFavoriteClient{}, programQueryTestNowFn).GetProgramDetail(ctx, 1001, 0)
	if err != nil {
		t.Fatalf("空集合详情失败: %v", err)
	}
	if len(got.ShowTimes) != 0 || len(got.Categories) != 0 ||
		got.Program.MinPrice.StringFixed(2) != "0.00" || got.Program.MaxPrice.StringFixed(2) != "0.00" {
		t.Fatalf("空集合应返回 [] 与 0.00，实际 %+v", got)
	}
}

// TestGetProgramDetail_Favorited 覆盖收藏状态补齐、缺省用户、RPC 失败降级
func TestGetProgramDetail_Favorited(t *testing.T) {
	ctx := context.Background()
	repo := &fakeProgramRepo{detail: sampleProgram(1001, 1)}

	cases := []struct {
		name         string
		userId       int64
		favorite     *fakeFavoriteClient
		want         bool
		wantRpcCalls int
	}{
		{
			name:         "已收藏",
			userId:       5001,
			favorite:     &fakeFavoriteClient{favorited: true},
			want:         true,
			wantRpcCalls: 1,
		},
		{
			name:         "未收藏",
			userId:       5001,
			favorite:     &fakeFavoriteClient{favorited: false},
			want:         false,
			wantRpcCalls: 1,
		},
		{
			name:         "缺省用户不调用收藏端口",
			userId:       0,
			favorite:     &fakeFavoriteClient{favorited: true},
			want:         false,
			wantRpcCalls: 0,
		},
		{
			name:         "收藏端口失败按未收藏降级",
			userId:       5001,
			favorite:     &fakeFavoriteClient{err: errors.New("user 服务不可用")},
			want:         false,
			wantRpcCalls: 1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			instance := NewProgramQueryImpl(repo, &fakeRemainStore{}, c.favorite, programQueryTestNowFn)
			got, err := instance.GetProgramDetail(ctx, 1001, c.userId)
			if err != nil {
				t.Fatalf("查询详情失败: %v", err)
			}
			if got.IsFavorite != c.want {
				t.Errorf("IsFavorite = %v, 期望 %v", got.IsFavorite, c.want)
			}
			if c.favorite.calls != c.wantRpcCalls {
				t.Errorf("收藏端口调用次数 = %d, 期望 %d", c.favorite.calls, c.wantRpcCalls)
			}
			if c.wantRpcCalls > 0 && (c.favorite.userId != c.userId || c.favorite.programId != 1001) {
				t.Errorf("收藏端口入参 = %d/%d, 期望 %d/1001", c.favorite.userId, c.favorite.programId, c.userId)
			}
		})
	}
}

// TestRemain 覆盖已初始化、未初始化与票档不属于节目
func TestRemain(t *testing.T) {
	ctx := context.Background()
	categories := map[int64][]*entity.TicketCategory{1001: {sampleCategory(3001, 1001, 2001, "380.00")}}

	cases := []struct {
		name       string
		categoryId int64
		single     int64
		want       int64
		wantErr    error
	}{
		{"已初始化", 3001, 5, 5, nil},
		{"未初始化", 3001, -1, 0, nil},
		{"票档不属于节目", 9999, 5, 0, errorx.ErrTicketCategoryNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeProgramRepo{detail: sampleProgram(1001, 1), categories: categories}
			instance := NewProgramQueryImpl(repo, &fakeRemainStore{single: tc.single}, &fakeFavoriteClient{}, programQueryTestNowFn)
			got, err := instance.Remain(ctx, 1001, tc.categoryId)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("期望 %v，实际 %v", tc.wantErr, err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("期望 %d，实际 %d, %v", tc.want, got, err)
			}
		})
	}
}

// TestGetProgramTypeTree 覆盖可见性、父链归属、同层排序与根剪枝
func TestGetProgramTypeTree(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name      string
		nodes     []*entity.ProgramType
		wantRoots int
		wantIds   []int64
	}{
		{
			name: "停用的叶子不出现",
			nodes: []*entity.ProgramType{
				sampleProgramType(1, 0, 0, 1),
				sampleProgramType(11, 1, 1, 1),
				sampleProgramType(12, 1, 2, 0),
			},
			wantRoots: 1,
			wantIds:   []int64{1, 11},
		},
		{
			name: "父节点停用导致整枝隐藏",
			nodes: []*entity.ProgramType{
				sampleProgramType(1, 0, 0, 1),
				sampleProgramType(11, 1, 1, 0),
				sampleProgramType(12, 11, 2, 1),
			},
			wantRoots: 0,
			wantIds:   []int64{},
		},
		{
			name: "父链上一级停用导致间接隐藏",
			nodes: []*entity.ProgramType{
				sampleProgramType(1, 0, 0, 1),
				sampleProgramType(11, 1, 1, 0),
				sampleProgramType(12, 11, 2, 1),
				sampleProgramType(13, 12, 3, 1),
			},
			wantRoots: 0,
			wantIds:   []int64{},
		},
		{
			name: "父类型不存在导致节点不出现",
			nodes: []*entity.ProgramType{
				sampleProgramType(1, 0, 0, 1),
				sampleProgramType(11, 1, 1, 1),
				sampleProgramType(12, 999, 2, 1),
				sampleProgramType(13, 12, 3, 1),
			},
			wantRoots: 1,
			wantIds:   []int64{1, 11},
		},
		{
			name: "同层按 Sort 升序且 Sort 相同按 ID 升序",
			nodes: []*entity.ProgramType{
				sampleProgramType(201, 0, 1, 1),
				sampleProgramType(202, 0, 1, 1),
				sampleProgramType(203, 0, 0, 1),
				sampleProgramType(301, 201, 0, 1),
				sampleProgramType(303, 203, 0, 1),
				sampleProgramType(101, 202, 2, 1),
				sampleProgramType(103, 202, 1, 1),
				sampleProgramType(105, 202, 1, 1),
			},
			wantRoots: 3,
			wantIds:   []int64{203, 303, 201, 301, 202, 103, 105, 101},
		},
		{
			name: "子节点全部停用导致根被剪枝",
			nodes: []*entity.ProgramType{
				sampleProgramType(1, 0, 0, 1),
				sampleProgramType(11, 1, 1, 0),
				sampleProgramType(12, 1, 2, 0),
			},
			wantRoots: 0,
			wantIds:   []int64{},
		},
		{
			name:      "空数据返回空切片",
			nodes:     nil,
			wantRoots: 0,
			wantIds:   []int64{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance := NewProgramQueryImpl(&fakeProgramRepo{programTypes: tc.nodes}, &fakeRemainStore{}, &fakeFavoriteClient{}, programQueryTestNowFn)
			got, err := instance.GetProgramTypeTree(ctx)
			if err != nil {
				t.Fatalf("组树失败: %v", err)
			}
			if got == nil {
				t.Fatal("无可见节点时应返回空切片而非 nil")
			}
			if len(got) != tc.wantRoots {
				t.Fatalf("期望 %d 个根，实际 %d 个: %v", tc.wantRoots, len(got), collectTypeIds(t, got))
			}
			if ids := collectTypeIds(t, got); !slices.Equal(ids, tc.wantIds) {
				t.Fatalf("期望节点序列 %v，实际 %v", tc.wantIds, ids)
			}
		})
	}
}
