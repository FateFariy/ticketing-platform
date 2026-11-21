package adapter

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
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

// TagNormalizer 标签归一端口：把记忆取值归一为目录规范值
type TagNormalizer interface {
	// NormalizeTags 同维度批量解析取值，返回与入参等长的候选数组；单值无候选返回空切片
	NormalizeTags(ctx context.Context, kind enum.TagKind, values []string) ([][]string, error)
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

// AppliedSpecStore 生效规格的会话级缓存，读写失败只记日志不阻断检索
type AppliedSpecStore interface {
	// Load 读取会话的生效规格，未命中或解析失败返回 nil
	Load(ctx context.Context, conversationId string) *vo.AppliedSpec

	// Save 写入会话的生效规格
	Save(ctx context.Context, conversationId string, spec *vo.AppliedSpec)
}
