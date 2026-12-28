package logic

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/program/internal/error"
)

// fakeSeatInventoryStore 记录入参并返回预置结果
type fakeSeatInventoryStore struct {
	initInput        *vo.InitProgramInput
	initInputs       []*vo.InitProgramInput
	initErr          error
	initErrByProgram map[int64]error
	lockInput        *vo.LockSeatsInput
	lockOutput       *vo.LockSeatsOutput
	lockErr          error
	releaseInput     *vo.OperateSeatsInput
	confirmInput     *vo.OperateSeatsInput
	operateOut       *vo.OperateSeatsOutput
	operateErr       error
}

var _ adapter.SeatInventoryStore = (*fakeSeatInventoryStore)(nil)

func (f *fakeSeatInventoryStore) InitProgram(_ context.Context, in *vo.InitProgramInput) error {
	f.initInput = in
	f.initInputs = append(f.initInputs, in)
	if err, ok := f.initErrByProgram[in.ProgramId]; ok {
		return err
	}
	return f.initErr
}

func (f *fakeSeatInventoryStore) LockSeats(_ context.Context, in *vo.LockSeatsInput) (*vo.LockSeatsOutput, error) {
	f.lockInput = in
	return f.lockOutput, f.lockErr
}

func (f *fakeSeatInventoryStore) ReleaseSeats(_ context.Context, in *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error) {
	f.releaseInput = in
	return f.operateOut, f.operateErr
}

func (f *fakeSeatInventoryStore) ConfirmSeats(_ context.Context, in *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error) {
	f.confirmInput = in
	return f.operateOut, f.operateErr
}

func (f *fakeSeatInventoryStore) RefundSeats(_ context.Context, _ *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error) {
	return f.operateOut, f.operateErr
}

func (f *fakeSeatInventoryStore) GetLockResult(_ context.Context,
	_ *vo.GetLockResultInput) (*vo.GetLockResultOutput, error) {
	return nil, nil
}

// TestSeatInventoryImpl_initProgram 验证票档与座位按票档聚合后交给库存端口
func TestSeatInventoryImpl_initProgram(t *testing.T) {
	repo := &fakeProgramRepo{
		categories: map[int64][]*entity.TicketCategory{
			1001: {
				{ID: 3001, ProgramId: 1001, Price: common.RequireFromString("380.00"), Total: 2},
				{ID: 3002, ProgramId: 1001, Price: common.RequireFromString("180.00"), Total: 1},
			},
		},
		seats: []*entity.Seat{
			{ID: 3001001, ProgramId: 1001, TicketCategoryId: 3001, RowNo: 1, ColNo: 1},
			{ID: 3001002, ProgramId: 1001, TicketCategoryId: 3001, RowNo: 1, ColNo: 2},
		},
	}
	store := &fakeSeatInventoryStore{}
	impl := NewSeatInventoryImpl(repo, store)

	if err := impl.initProgram(context.Background(), 1001); err != nil {
		t.Fatalf("初始化库存失败: %v", err)
	}
	if store.initInput == nil || len(store.initInput.Categories) != 2 {
		t.Fatalf("初始化入参不符合预期: %+v", store.initInput)
	}
	if got := len(store.initInput.Categories[0].Seats); got != 2 {
		t.Fatalf("票档 3001 座位数应为 2，实际 %d", got)
	}
	if got := len(store.initInput.Categories[1].Seats); got != 0 {
		t.Fatalf("票档 3002 无座位，实际 %d", got)
	}
}

// TestSeatInventoryImpl_initProgram_RepoError 验证查询座位失败时透传错误且不调用端口
func TestSeatInventoryImpl_initProgram_RepoError(t *testing.T) {
	repo := &fakeProgramRepo{
		categories: map[int64][]*entity.TicketCategory{1001: {{ID: 3001, Total: 1}}},
		seatsErr:   errors.New("db down"),
	}
	store := &fakeSeatInventoryStore{}
	impl := NewSeatInventoryImpl(repo, store)

	if err := impl.initProgram(context.Background(), 1001); err == nil {
		t.Fatal("座位查询失败应返回错误")
	}
	if store.initInput != nil {
		t.Fatal("座位查询失败时不应调用库存端口")
	}
}

// TestSeatInventoryImpl_LockSeats_Invalid 验证锁座参数校验
func TestSeatInventoryImpl_LockSeats_Invalid(t *testing.T) {
	cases := []struct {
		name string
		in   *vo.LockSeatsInput
	}{
		{name: "节目非法", in: &vo.LockSeatsInput{ProgramId: 0, TicketCategoryId: 3001, Count: 1, Type: enum.SeatSelectRandom}},
		{name: "数量非法", in: &vo.LockSeatsInput{ProgramId: 1001, TicketCategoryId: 3001, Count: 0, Type: enum.SeatSelectRandom}},
		{name: "类型非法", in: &vo.LockSeatsInput{ProgramId: 1001, TicketCategoryId: 3001, Count: 1, Type: enum.SeatSelectType(9)}},
		{name: "指定座位为空", in: &vo.LockSeatsInput{ProgramId: 1001, TicketCategoryId: 3001, Count: 1, Type: enum.SeatSelectSpecified}},
		{name: "去重后数量不符", in: &vo.LockSeatsInput{ProgramId: 1001, TicketCategoryId: 3001, Count: 2, Type: enum.SeatSelectSpecified, SeatIds: []int64{1, 1}}},
		{name: "随机分配多张", in: &vo.LockSeatsInput{ProgramId: 1001, TicketCategoryId: 3001, Count: 2, Type: enum.SeatSelectRandom}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeSeatInventoryStore{}
			impl := NewSeatInventoryImpl(&fakeProgramRepo{}, store)
			_, err := impl.LockSeats(context.Background(), tc.in)
			if common.AsBizError(err).Code != common.ErrInvalidParam.Code {
				t.Fatalf("应返回参数错误，实际 %v", err)
			}
			if store.lockInput != nil {
				t.Fatal("参数非法时不应调用库存端口")
			}
		})
	}
}

// TestSeatInventoryImpl_LockSeats_Success 验证指定座位去重后就交给端口
func TestSeatInventoryImpl_LockSeats_Success(t *testing.T) {
	store := &fakeSeatInventoryStore{
		lockOutput: &vo.LockSeatsOutput{
			Seats: []*vo.LockedSeat{
				{SeatId: 12, RowNo: 1, ColNo: 2, Price: common.RequireFromString("380.00"), TicketCategoryId: 3001},
				{SeatId: 11, RowNo: 1, ColNo: 1, Price: common.RequireFromString("380.00"), TicketCategoryId: 3001},
			},
			BeforeRemain: 100,
			AfterRemain:  98,
		},
	}
	impl := NewSeatInventoryImpl(&fakeProgramRepo{}, store)
	result, err := impl.LockSeats(context.Background(), &vo.LockSeatsInput{
		ProgramId: 1001, TicketCategoryId: 3001, Type: enum.SeatSelectSpecified,
		SeatIds: []int64{12, 11, 12}, Count: 2, Price: common.RequireFromString("380.00"),
		UserId: 9001, Identifier: "ORDER-1",
	})
	if err != nil {
		t.Fatalf("锁座失败: %v", err)
	}
	if store.lockInput == nil || len(store.lockInput.SeatIds) != 2 || store.lockInput.SeatIds[0] != 12 || store.lockInput.SeatIds[1] != 11 {
		t.Fatalf("去重后座位不符合预期: %+v", store.lockInput)
	}
	if len(result.Seats) != 2 || result.Seats[0].TicketCategoryId != 3001 || result.AfterRemain != 98 {
		t.Fatalf("锁座结果不符合预期: %+v", result)
	}
}

// TestSeatInventoryImpl_LockSeats_StoreError 验证库存错误原样透传
func TestSeatInventoryImpl_LockSeats_StoreError(t *testing.T) {
	store := &fakeSeatInventoryStore{lockErr: errorx.ErrSeatOccupied}
	impl := NewSeatInventoryImpl(&fakeProgramRepo{}, store)
	_, err := impl.LockSeats(context.Background(), &vo.LockSeatsInput{
		ProgramId: 1001, TicketCategoryId: 3001, Type: enum.SeatSelectRandom, Count: 1,
		Price: common.RequireFromString("380.00"),
	})
	if common.AsBizError(err).Code != errorx.ErrSeatOccupied.Code {
		t.Fatalf("应透传座位已锁定，实际 %v", err)
	}
}

// TestSeatInventoryImpl_OperateSeats 验证参数校验与释放/确认分发
func TestSeatInventoryImpl_OperateSeats(t *testing.T) {
	cases := []struct {
		name      string
		in        *vo.OperateSeatsInput
		wantCode  int
		wantField string
	}{
		{
			name:     "票档非法",
			in:       &vo.OperateSeatsInput{ProgramId: 1001, OrderNo: 1, Status: enum.SeatOperateRelease, SeatIds: []int64{1}},
			wantCode: common.ErrInvalidParam.Code,
		},
		{
			name:     "释放座位为空(按订单标识定位)",
			in:       &vo.OperateSeatsInput{ProgramId: 1001, TicketCategoryId: 3001, OrderNo: 1, Status: enum.SeatOperateRelease},
			wantCode: 0,
		},
		{
			name:     "状态非法",
			in:       &vo.OperateSeatsInput{ProgramId: 1001, TicketCategoryId: 3001, OrderNo: 1, Status: enum.SeatOperateType(9), SeatIds: []int64{1}},
			wantCode: common.ErrInvalidParam.Code,
		},
		{
			name:      "释放",
			in:        &vo.OperateSeatsInput{ProgramId: 1001, TicketCategoryId: 3001, OrderNo: 1, Status: enum.SeatOperateRelease, SeatIds: []int64{1, 1}},
			wantCode:  0,
			wantField: "release",
		},
		{
			name:      "确认",
			in:        &vo.OperateSeatsInput{ProgramId: 1001, TicketCategoryId: 3001, OrderNo: 1, Status: enum.SeatOperateConfirm, SeatIds: []int64{1}},
			wantCode:  0,
			wantField: "confirm",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeSeatInventoryStore{operateOut: &vo.OperateSeatsOutput{BeforeRemain: 10, AfterRemain: 11}}
			impl := NewSeatInventoryImpl(&fakeProgramRepo{}, store)
			result, err := impl.OperateSeats(context.Background(), tc.in)
			if tc.wantCode != 0 {
				if common.AsBizError(err).Code != tc.wantCode {
					t.Fatalf("应返回业务码 %d，实际 %v", tc.wantCode, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("操作失败: %v", err)
			}
			if result.AfterRemain != 11 {
				t.Fatalf("余量结果不符合预期: %+v", result)
			}
			if tc.wantField == "release" && (store.releaseInput == nil || len(store.releaseInput.SeatIds) != 1) {
				t.Fatal("释放应调用 ReleaseSeats 并传入去重座位")
			}
			if tc.wantField == "confirm" && store.confirmInput == nil {
				t.Fatal("确认应调用 ConfirmSeats")
			}
		})
	}
}

// TestSeatInventoryImpl_InitUpcoming 验证开售前窗口筛选与单节目失败隔离
func TestSeatInventoryImpl_InitUpcoming(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	repo := &fakeProgramRepo{
		categories: map[int64][]*entity.TicketCategory{
			1001: {{ID: 3001, ProgramId: 1001, Total: 1}},
			1002: {{ID: 3002, ProgramId: 1002, Total: 1}},
			1003: {{ID: 3003, ProgramId: 1003, Total: 1}},
		},
		windowIds: []int64{1001, 1002, 1003},
	}
	store := &fakeSeatInventoryStore{
		initErrByProgram: map[int64]error{1002: errorx.ErrStockInitMismatch},
	}
	impl := NewSeatInventoryImpl(repo, store)

	to := now.AddDate(0, 0, 5)
	err := impl.InitUpcoming(context.Background(), now, to)
	if !errors.Is(err, errorx.ErrStockInitMismatch) || !strings.Contains(err.Error(), "1002") {
		t.Fatalf("应返回含节目 1002 上下文的聚合错误，实际 %v", err)
	}
	if repo.windowFrom != now || repo.windowTo != to {
		t.Fatalf("窗口不符合预期: from=%v to=%v", repo.windowFrom, repo.windowTo)
	}
	if len(store.initInputs) != 3 {
		t.Fatalf("单节目失败不应中断其余节目，期望 3 次初始化调用，实际 %d", len(store.initInputs))
	}
	gotIds := []int64{store.initInputs[0].ProgramId, store.initInputs[1].ProgramId, store.initInputs[2].ProgramId}
	if gotIds[0] != 1001 || gotIds[1] != 1002 || gotIds[2] != 1003 {
		t.Fatalf("初始化节目顺序不符合预期: %v", gotIds)
	}
}
