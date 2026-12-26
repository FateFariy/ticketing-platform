// Package cron 实现 program 服务的定时入站任务
package cron

import (
	"context"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/logic"
)

// InventoryInitJob 把定时回调映射到开售前节目库存初始化
type InventoryInitJob struct {
	inventory logic.SeatInventoryLogic
	aheadDays int
	now       func() time.Time
}

// NewInventoryInitJob 创建库存初始化定时任务，窗口天数由配置注入
func NewInventoryInitJob(inventory logic.SeatInventoryLogic, aheadDays int) *InventoryInitJob {
	return &InventoryInitJob{
		inventory: inventory,
		aheadDays: aheadDays,
		now:       time.Now,
	}
}

// Handle 计算开售前时间窗口并执行一轮库存初始化，失败交由调度器记录
func (j *InventoryInitJob) Handle(ctx context.Context) error {
	from := j.now()
	to := from.AddDate(0, 0, j.aheadDays)
	if err := j.inventory.InitUpcoming(ctx, from, to); err != nil {
		return err
	}
	logx.WithContext(ctx).Infof("[program] 开售前库存初始化完成: from=%s to=%s",
		from.Format(time.DateTime), to.Format(time.DateTime))
	return nil
}
