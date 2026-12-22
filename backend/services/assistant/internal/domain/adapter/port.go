package adapter

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// Emitter 按轮的事件发射口，实现将事件写入 SSE 流
type Emitter interface {
	Emit(ctx context.Context, e vo.Event) error
}

// AgentRunner 单轮生成端口
type AgentRunner interface {
	AgentRun(ctx context.Context, in *vo.RunInput, emit Emitter) (*vo.RunResult, error)
}

// AbortSignal 本域跨实例中止信号
type AbortSignal interface {
	Publish(ctx context.Context, runId string) error
	Subscribe(ctx context.Context, onAbort func(runId string)) error
}

// ProgramQueryClient 节目检索与批量取回端口，pb 翻译由适配层完成
type ProgramQueryClient interface {
	// SearchPrograms 按规格检索已上架节目，返回余量快照
	SearchPrograms(ctx context.Context, q *vo.ProgramQuery) ([]*vo.ProgramHit, error)

	// ListProgramAttributes 按 ID 批量取回可归约的节目属性，入参去重、只含已上架，以节目 ID 为 key
	ListProgramAttributes(ctx context.Context, programIds []int64) (map[int64]*vo.ProgramHit, error)

	// GetProgramDetail 按 ID 查询节目详情，返回含简介全文与实时余量快照的命中
	GetProgramDetail(ctx context.Context, programId int64) (*vo.ProgramHit, error)
}

// TagNormalizer 标签归一端口：把取值归一为目录规范值
type TagNormalizer interface {
	// NormalizeTags 多维度一次归一，结果与入参组等长同序；单组失败只置该组 Err
	NormalizeTags(ctx context.Context, items []*vo.TagNormalizeItem) ([]*vo.TagNormalizeItemResult, error)
}

// FavoriteSignalSource 收藏信号来源：拉取收藏节目并补齐属性后归约
type FavoriteSignalSource interface {
	// Load 加载用户的收藏信号，error 表示该路不可用
	Load(ctx context.Context, userId int64) (*vo.FavoriteSignals, error)
}

// WatchSignalSource 观看历史信号来源：由已支付订单推导节目并补齐属性后归约
type WatchSignalSource interface {
	// Load 加载用户的观看历史信号，error 表示该路不可用
	Load(ctx context.Context, userId int64) (*vo.WatchSignals, error)
}

// WorkingMemoryStore 会话级工作记忆缓存，读写失败返回 error 由调用方决定处理
type WorkingMemoryStore interface {
	// Load 读取会话的工作记忆：未命中返回 (nil, nil)，读取或解析失败返回 error
	Load(ctx context.Context, conversationId string) (*vo.WorkingMemory, error)

	// Save 写入会话的工作记忆：序列化或写入失败返回 error
	Save(ctx context.Context, conversationId string, memory *vo.WorkingMemory) error
}
