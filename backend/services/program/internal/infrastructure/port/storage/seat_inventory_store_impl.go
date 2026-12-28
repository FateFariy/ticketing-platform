package storage

import (
	"context"
	"embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/program/internal/error"
)

//go:embed lua/*.lua
var seatInventoryLuaFS embed.FS

var (
	initSeatsScript    = redis.NewScript(mustReadSeatLua("lua/init.lua"))
	lockSeatsScript    = redis.NewScript(mustReadSeatLua("lua/lock.lua"))
	releaseSeatsScript = redis.NewScript(mustReadSeatLua("lua/release.lua"))
	confirmSeatsScript = redis.NewScript(mustReadSeatLua("lua/confirm.lua"))
	refundSeatsScript  = redis.NewScript(mustReadSeatLua("lua/refund.lua"))
	lockResultScript   = redis.NewScript(mustReadSeatLua("lua/lock_result.lua"))
)

// SeatInventoryStoreImpl 基于 Redis Lua 的座位库存实现
type SeatInventoryStoreImpl struct {
	rdb *redis.Client // Redis 客户端
}

var _ adapter.SeatInventoryStore = (*SeatInventoryStoreImpl)(nil)

// NewSeatInventoryStore 创建座位库存实现
func NewSeatInventoryStore(rdb *redis.Client) *SeatInventoryStoreImpl {
	return &SeatInventoryStoreImpl{rdb: rdb}
}

// InitProgram 逐个票档初始化可售池、余量与单价
func (s *SeatInventoryStoreImpl) InitProgram(ctx context.Context, in *vo.InitProgramInput) error {
	for _, category := range in.Categories {
		k := seatKeys{ProgramId: in.ProgramId, TicketCategoryId: category.TicketCategoryId}
		keys := []string{k.NoSold(), k.Lock(), k.Sold(), k.Remain(), k.Price()}
		args := []any{
			utils.ToString(category.TicketCategoryId),
			utils.ToString(category.Total),
			category.Price.StringFixed(2),
			encodeSeats(category.Seats),
		}
		if err := s.run(ctx, initSeatsScript, keys, args...); err != nil {
			return fmt.Errorf("初始化节目 %d 票档 %d 库存: %w", in.ProgramId, category.TicketCategoryId, err)
		}
	}
	return nil
}

// LockSeats 调用锁座脚本，返回锁定座位与余量变化
func (s *SeatInventoryStoreImpl) LockSeats(ctx context.Context, in *vo.LockSeatsInput) (*vo.LockSeatsOutput, error) {
	k := seatKeys{ProgramId: in.ProgramId, TicketCategoryId: in.TicketCategoryId}
	keys := []string{
		k.NoSold(), k.Lock(), k.Sold(), k.Remain(), k.Price(), k.OrderIndex(in.Identifier),
		k.Failed(in.Identifier),
	}
	args := []any{
		utils.ToString(in.TicketCategoryId),
		in.Identifier,
		utils.ToString(in.Type),
		utils.ToString(in.Count),
		utils.Join(in.SeatIds, ","),
		in.Price.StringFixed(2),
	}
	values, err := s.eval(ctx, lockSeatsScript, keys, args...)
	if err != nil {
		return nil, fmt.Errorf("锁定票档 %d 座位: %w", in.TicketCategoryId, err)
	}
	if err := checkLuaCode(values); err != nil {
		return nil, fmt.Errorf("锁定票档 %d 座位: %w", in.TicketCategoryId, err)
	}
	if len(values) < 4 {
		return nil, fmt.Errorf("锁定票档 %d 座位: 脚本返回值不完整", in.TicketCategoryId)
	}
	seats, err := parseSeats(utils.ToString(values[1]), in.TicketCategoryId)
	if err != nil {
		return nil, fmt.Errorf("锁定票档 %d 座位: %w", in.TicketCategoryId, err)
	}
	before, err := utils.MustConvert[int64](values[2])
	if err != nil {
		return nil, fmt.Errorf("锁定票档 %d 座位: 解析变更前余量: %w", in.TicketCategoryId, err)
	}
	after, err := utils.MustConvert[int64](values[3])
	if err != nil {
		return nil, fmt.Errorf("锁定票档 %d 座位: 解析变更后余量: %w", in.TicketCategoryId, err)
	}
	return &vo.LockSeatsOutput{
		Seats:        seats,
		BeforeRemain: before,
		AfterRemain:  after,
	}, nil
}

// ReleaseSeats 调用释放脚本，把锁定座位迁回可售池
func (s *SeatInventoryStoreImpl) ReleaseSeats(ctx context.Context, in *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error) {
	identifier := utils.ToString(in.OrderNo)
	k := (*seatKeys)(in)
	keys := []string{k.NoSold(), k.Lock(), k.Sold(), k.Remain(), k.OrderIndex(identifier)}
	args := []any{utils.ToString(in.TicketCategoryId), identifier, utils.Join(in.SeatIds, ",")}
	return s.runOperate(ctx, releaseSeatsScript, keys, args, in.TicketCategoryId)
}

// ConfirmSeats 调用确认脚本，把锁定座位迁入已售池
func (s *SeatInventoryStoreImpl) ConfirmSeats(ctx context.Context, in *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error) {
	identifier := utils.ToString(in.OrderNo)
	k := (*seatKeys)(in)
	keys := []string{k.Lock(), k.Sold(), k.Remain(), k.OrderIndex(identifier)}
	args := []any{utils.ToString(in.TicketCategoryId), utils.Join(in.SeatIds, ",")}
	return s.runOperate(ctx, confirmSeatsScript, keys, args, in.TicketCategoryId)
}

// RefundSeats 退款回补：把已售池座位迁回可售池并回补余量，非已售座位视为幂等空操作
func (s *SeatInventoryStoreImpl) RefundSeats(ctx context.Context, in *vo.OperateSeatsInput) (*vo.OperateSeatsOutput, error) {
	k := (*seatKeys)(in)
	keys := []string{k.NoSold(), k.Lock(), k.Sold(), k.Remain()}
	args := []any{utils.ToString(in.TicketCategoryId), utils.Join(in.SeatIds, ",")}
	return s.runOperate(ctx, refundSeatsScript, keys, args, in.TicketCategoryId)
}

// GetLockResult 回查锁座结果三态：票档由入参带入，原子读取订单座位索引与失败标记
func (s *SeatInventoryStoreImpl) GetLockResult(ctx context.Context, in *vo.GetLockResultInput) (*vo.GetLockResultOutput, error) {
	identifier := utils.ToString(in.OrderNo)
	k := seatKeys{ProgramId: in.ProgramId, TicketCategoryId: in.TicketCategoryId}

	// 三态是业务状态而非错误码，不走 checkLuaCode
	values, err := s.eval(ctx, lockResultScript, []string{k.OrderIndex(identifier), k.Failed(identifier)})
	if err != nil {
		return nil, fmt.Errorf("回查订单 %d 锁座状态: %w", in.OrderNo, err)
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("回查订单 %d 锁座状态: 脚本未返回状态", in.OrderNo)
	}
	stateCode, err := utils.MustConvert[int64](values[0])
	if err != nil {
		return nil, fmt.Errorf("回查订单 %d 锁座状态: 解析状态: %w", in.OrderNo, err)
	}
	out := &vo.GetLockResultOutput{}
	switch stateCode {
	case 0:
		out.State = enum.LockResultStatePending
	case 1:
		if len(values) < 2 {
			return nil, fmt.Errorf("回查订单 %d 锁座状态: 脚本返回值不完整", in.OrderNo)
		}
		seats, parseErr := parseSeats(utils.ToString(values[1]), in.TicketCategoryId)
		if parseErr != nil {
			return nil, fmt.Errorf("回查订单 %d 锁座状态: %w", in.OrderNo, parseErr)
		}
		out.State = enum.LockResultStateLocked
		out.Seats = seats
	case 2:
		out.State = enum.LockResultStateFailed
	}
	return out, nil
}

// runOperate 执行操作脚本并解析返回的余量变化
func (s *SeatInventoryStoreImpl) runOperate(ctx context.Context, script *redis.Script,
	keys []string, args []any, ticketCategoryId int64) (*vo.OperateSeatsOutput, error) {
	values, err := s.eval(ctx, script, keys, args...)
	if err != nil {
		return nil, fmt.Errorf("操作票档 %d 座位: %w", ticketCategoryId, err)
	}
	if err := checkLuaCode(values); err != nil {
		return nil, fmt.Errorf("操作票档 %d 座位: %w", ticketCategoryId, err)
	}
	if len(values) < 3 {
		return nil, fmt.Errorf("操作票档 %d 座位: 脚本返回值不完整", ticketCategoryId)
	}
	before, err := utils.MustConvert[int64](values[1])
	if err != nil {
		return nil, fmt.Errorf("操作票档 %d 座位: 解析变更前余量: %w", ticketCategoryId, err)
	}
	after, err := utils.MustConvert[int64](values[2])
	if err != nil {
		return nil, fmt.Errorf("操作票档 %d 座位: 解析变更后余量: %w", ticketCategoryId, err)
	}
	return &vo.OperateSeatsOutput{BeforeRemain: before, AfterRemain: after}, nil
}

// run 执行脚本并只做错误码校验
func (s *SeatInventoryStoreImpl) run(ctx context.Context, script *redis.Script, keys []string, args ...any) error {
	values, err := s.eval(ctx, script, keys, args...)
	if err != nil {
		return err
	}
	return checkLuaCode(values)
}

// eval 执行脚本并把返回值归一为切片
func (s *SeatInventoryStoreImpl) eval(ctx context.Context, script *redis.Script, keys []string, args ...any) ([]any, error) {
	result, err := script.Run(ctx, s.rdb, keys, args...).Result()
	if err != nil {
		return nil, err
	}
	values, ok := result.([]any)
	if !ok {
		return nil, fmt.Errorf("库存脚本返回值类型异常: %T", result)
	}
	return values, nil
}

// checkLuaCode 校验脚本返回的业务码
func checkLuaCode(values []any) error {
	if len(values) == 0 {
		return fmt.Errorf("库存脚本未返回业务码")
	}
	code, err := utils.MustConvert[int64](values[0])
	if err != nil {
		return fmt.Errorf("解析库存脚本业务码: %w", err)
	}
	return luaBizError(code)
}

// luaBizError 把脚本业务码映射为领域错误
func luaBizError(code int64) error {
	switch code {
	case 0:
		return nil
	case 1001:
		return common.ErrInvalidParam
	case 3002:
		return errorx.ErrSeatNotFound
	case 3003:
		return errorx.ErrRemainNotEnough
	case 3004:
		return errorx.ErrSeatOccupied
	case 3005:
		return errorx.ErrSeatSold
	case 3006:
		return errorx.ErrPriceMismatch
	case 3007:
		return errorx.ErrTicketCategoryNotFound
	case 3008:
		return errorx.ErrStockInitMismatch
	default:
		return fmt.Errorf("库存脚本返回未知错误码 %d", code)
	}
}

// mustReadSeatLua 读取编译期嵌入的脚本，缺失视为装配错误
func mustReadSeatLua(name string) string {
	content, err := seatInventoryLuaFS.ReadFile(name)
	if err != nil {
		panic(fmt.Sprintf("program: 读取库存脚本 %s 失败: %v", name, err))
	}
	return string(content)
}

// encodeSeats 把座位编码为 "seatId:row:col|..."
func encodeSeats(seats []*entity.Seat) string {
	codes := utils.Map(seats, func(seat *entity.Seat) string {
		return utils.Join([]any{seat.ID, seat.RowNo, seat.ColNo}, ":")
	})
	return utils.Join(codes, "|")
}

// parseSeats 解析 "seatId:row:col:price|..." 为锁定座位
func parseSeats(encoded string, ticketCategoryId int64) ([]*vo.LockedSeat, error) {
	if encoded == "" {
		return []*vo.LockedSeat{}, nil
	}
	parts := strings.Split(encoded, "|")
	seats := make([]*vo.LockedSeat, 0, len(parts))
	for _, part := range parts {
		fields := strings.Split(part, ":")
		if len(fields) != 4 {
			return nil, fmt.Errorf("座位编码非法: %q", part)
		}
		seatId, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("座位 ID 非法: %q", fields[0])
		}
		rowNo, err := strconv.ParseInt(fields[1], 10, 32)
		if err != nil {
			return nil, fmt.Errorf("座位排号非法: %q", fields[1])
		}
		colNo, err := strconv.ParseInt(fields[2], 10, 32)
		if err != nil {
			return nil, fmt.Errorf("座位列号非法: %q", fields[2])
		}
		price, err := common.NewFromString(fields[3])
		if err != nil {
			return nil, fmt.Errorf("座位单价非法: %q", fields[3])
		}
		seats = append(seats, &vo.LockedSeat{
			SeatId:           seatId,
			RowNo:            int32(rowNo),
			ColNo:            int32(colNo),
			Price:            price,
			TicketCategoryId: ticketCategoryId,
		})
	}
	return seats, nil
}
