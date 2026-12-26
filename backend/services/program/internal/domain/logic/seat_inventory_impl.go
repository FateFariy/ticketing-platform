package logic

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
)

// SeatInventoryLogic 座位库存写能力
type SeatInventoryLogic interface {
	// InitUpcoming 按开售时间窗口批量初始化节目库存，单节目失败记录后继续
	InitUpcoming(ctx context.Context, from, to time.Time) error

	// LockSeats 锁定指定座位或随机分配
	LockSeats(ctx context.Context, in *vo.LockSeatsInput) (*vo.LockSeatsOutput, error)

	// OperateSeats 释放或确认座位
	OperateSeats(ctx context.Context, in *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error)

	// GetLockResult 回查锁座结果三态
	GetLockResult(ctx context.Context, in *vo.GetLockResultInput) (*vo.GetLockResultOutput, error)
}

// SeatInventoryImpl 座位库存用例实现
type SeatInventoryImpl struct {
	repo  adapter.ProgramRepository  // 节目仓储
	store adapter.SeatInventoryStore // 座位库存端口
}

var _ SeatInventoryLogic = (*SeatInventoryImpl)(nil)

// NewSeatInventoryImpl 创建座位库存用例
func NewSeatInventoryImpl(repo adapter.ProgramRepository, store adapter.SeatInventoryStore) *SeatInventoryImpl {
	return &SeatInventoryImpl{repo: repo, store: store}
}

// InitUpcoming 枚举开售时间窗口内节目并逐个初始化，单节目失败记录后继续其余节目
func (s *SeatInventoryImpl) InitUpcoming(ctx context.Context, from, to time.Time) error {
	ids, err := s.repo.ListProgramIdsBySaleWindow(ctx, from, to)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if err = s.initProgram(ctx, id); err != nil {
			errs = append(errs, fmt.Errorf("初始化节目 %d 库存: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// LockSeats 校验锁座参数并归一座位后交给库存端口
func (s *SeatInventoryImpl) LockSeats(ctx context.Context, in *vo.LockSeatsInput) (*vo.LockSeatsOutput, error) {
	if in.ProgramId <= 0 || in.TicketCategoryId <= 0 || in.Count <= 0 || !in.Type.IsValid() {
		return nil, common.ErrInvalidParam
	}
	switch in.Type {
	case enum.SeatSelectSpecified:
		seatIds := utils.Distinct(in.SeatIds)
		if len(seatIds) == 0 || int64(len(seatIds)) != in.Count {
			return nil, common.ErrInvalidParam
		}
		in.SeatIds = seatIds
	case enum.SeatSelectRandom:
		if in.Count != 1 {
			return nil, common.ErrInvalidParam
		}
		in.SeatIds = nil
	}
	return s.store.LockSeats(ctx, in)
}

// OperateSeats 校验后按状态执行释放或确认
func (s *SeatInventoryImpl) OperateSeats(ctx context.Context, in *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error) {
	if in.ProgramId <= 0 || in.TicketCategoryId <= 0 || in.OrderNo <= 0 || !in.Status.IsValid() {
		return nil, common.ErrInvalidParam
	}
	// 释放支持按订单标识定位（SeatIds 空），其余操作必须带座位集合
	if len(in.SeatIds) == 0 {
		if in.Status != enum.SeatOperateRelease {
			return nil, common.ErrInvalidParam
		}
		in.SeatIds = nil
		return s.store.ReleaseSeats(ctx, in)
	}
	in.SeatIds = utils.Distinct(in.SeatIds)
	switch in.Status {
	case enum.SeatOperateRelease:
		return s.store.ReleaseSeats(ctx, in)
	case enum.SeatOperateConfirm:
		return s.store.ConfirmSeats(ctx, in)
	case enum.SeatOperateRefund:
		return s.store.RefundSeats(ctx, in)
	}
	return nil, common.ErrInvalidParam
}

// GetLockResult 委托库存端口读取回查三态
func (s *SeatInventoryImpl) GetLockResult(ctx context.Context, in *vo.GetLockResultInput) (*vo.GetLockResultOutput, error) {
	return s.store.GetLockResult(ctx, in)
}

// initProgram 组装节目下票档与座位，交给库存端口初始化
func (s *SeatInventoryImpl) initProgram(ctx context.Context, programId int64) error {
	categoriesByProgram, err := s.repo.ListCategoriesByProgramIds(ctx, []int64{programId})
	if err != nil {
		return err
	}
	categories := categoriesByProgram[programId]
	if len(categories) == 0 {
		return nil
	}
	seats, err := s.repo.ListSeatsByProgramId(ctx, programId)
	if err != nil {
		return err
	}
	seatsByCategory := utils.GroupBy(seats, func(seat *entity.Seat) (int64, *entity.Seat) {
		return seat.TicketCategoryId, seat
	})
	mapper := func(category *entity.TicketCategory) *vo.InitCategoryInput {
		return &vo.InitCategoryInput{
			TicketCategoryId: category.ID,
			Total:            category.Total,
			Price:            category.Price,
			Seats:            seatsByCategory[category.ID],
		}
	}
	in := &vo.InitProgramInput{
		ProgramId:  programId,
		Categories: utils.Map(categories, mapper),
	}
	if err = s.store.InitProgram(ctx, in); err != nil {
		return err
	}
	return nil
}
