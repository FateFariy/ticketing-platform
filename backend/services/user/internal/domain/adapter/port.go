package adapter

import (
	"context"
	"time"

	"github.com/swiftbit/ticketing-platform/services/user/internal/domain/model/vo"
)

// LoginStateStore 登录状态端口：承载登录错误计数
type LoginStateStore interface {
	// CountLoginError 读取手机号当前连续登录错误次数；无记录返回 0
	CountLoginError(ctx context.Context, mobile string) (int64, error)

	// IncrLoginError 登录错误计数加一，首次计数时按 window 设置过期窗口
	IncrLoginError(ctx context.Context, mobile string, window time.Duration) error

	// ClearLoginError 清除手机号登录错误计数；无记录不报错
	ClearLoginError(ctx context.Context, mobile string) error
}

// ProgramQueryClient 节目查询端口，为收藏清单批量补齐节目摘要
type ProgramQueryClient interface {
	// ListProgramBriefs 按 programId 批量取收藏摘要，返回顺序与入参一致，未命中项不返回
	ListProgramBriefs(ctx context.Context, programIds []int64) ([]*vo.WishlistItem, error)
}
