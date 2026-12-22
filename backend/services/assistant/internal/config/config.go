// Package config 承载 assistant 服务的运行时配置
package config

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"
)

// Config assistant 服务运行时配置
type Config struct {
	pkgconfig.BaseConfig                  // Http / Rpc / Auth / Mysql / Redis / Grpc 基础块
	LLM                  LLMConf          // 对话模型配置
	Agent                AgentConf        // 智能体循环配置
	Memory               MemoryConf       // 长期记忆配置
	Conversation         ConversationConf // 会话租约配置
	History              HistoryConf      // 历史轮次回放配置
	Behavior             BehaviorConf     // 行为信号拉取配置
	Search               SearchConf       // 节目检索条数配置
	Rank                 RankConf         // 排序权重配置
	Relax                RelaxConf        // 条件放宽配置
}

// LLMConf 对话模型配置
type LLMConf struct {
	Provider      string        `json:",optional"`    // 模型供应商：openai | ark
	Model         string        `json:",optional"`    // 主模型名
	BaseURL       string        `json:",optional"`    // 接口地址：openai 必填，ark 缺省走官方地址
	APIKey        string        `json:",optional"`    // 接口密钥，生产由环境变量注入
	FallbackModel string        `json:",optional"`    // 主模型失败时的降级模型名
	Timeout       time.Duration `json:",default=60s"` // 单次请求超时
	Temperature   *float32      `json:",optional"`    // 采样温度，缺省不下发
	TopP          *float32      `json:",optional"`    // 核采样参数，缺省不下发
	MaxTokens     int           `json:",optional"`    // 单次最大输出 token，0 表示不下发
	Think         *bool         `json:",optional"`    // 深度思考开关，缺省不下发
}

// AgentConf 智能体循环配置
type AgentConf struct {
	MaxStep int `json:",default=12"` // 单轮最大推理步数
}

// MemoryConf 长期记忆配置
type MemoryConf struct {
	Enabled bool `json:",default=true"` // 是否启用长期记忆
}

// ConversationConf 会话租约与留存配置
type ConversationConf struct {
	LeaseTTL            time.Duration `json:",default=90s"` // 会话占用租约有效期
	TouchInterval       time.Duration `json:",default=30s"` // 租约续期间隔
	RetentionWindow     time.Duration `json:",default=72h"` // 历史轮次留存窗口
	WorkingMemoryTTL    time.Duration `json:",default=30m"` // 工作记忆缓存有效期
	WorkingMemoryMaxIds int           `json:",default=50"`  // 工作记忆保留的已检索节目 ID 上限
}

// HistoryConf 历史轮次回放配置
type HistoryConf struct {
	HistoryRounds int           `json:",default=6"`   // 回放的历史轮次数
	InjectWindow  time.Duration `json:",default=30m"` // 历史注入窗口，仅作用于注入 LLM 的历史问答对
}

// BehaviorConf 行为信号单用户拉取：Limit 为默认条数，MaxLimit 为 Request 超限时的截断上限
type BehaviorConf struct {
	CacheTTL time.Duration `json:",default=5m"` // 行为信号缓存有效期
	Limit    int           `json:",default=20"` // 默认拉取条数
	MaxLimit int           `json:",default=50"` // 请求超限时的截断上限
}

// SearchConf 检索条数：初始 limit、翻倍重查上限与供给阈值，以及检索入口解析开关
type SearchConf struct {
	Limit            int32 `json:",default=20"`   // 初始检索条数
	MaxLimit         int32 `json:",default=50"`   // 翻倍重查上限
	MinResults       int32 `json:",default=3"`    // 过滤后可见节目数的供给阈值，低于该值进入翻倍与放宽
	NormalizeEnabled bool  `json:",default=true"` // 是否在检索入口把标签与城市归一为目录规范值
}

// RankConf 权重直接以 common.Decimal 声明
type RankConf struct {
	Relevance    common.Decimal `json:",default=0.35"` // 语义相关度权重
	Favorite     common.Decimal `json:",default=0.15"` // 收藏信号权重
	History      common.Decimal `json:",default=0.12"` // 观看历史权重
	Preference   common.Decimal `json:",default=0.08"` // 偏好权重
	Availability common.Decimal `json:",default=0.20"` // 余票可用性权重
	Timing       common.Decimal `json:",default=0.10"` // 时间匹配权重
	Repeat       common.Decimal `json:",default=0.10"` // 重复推荐惩罚权重
}

// RelaxConf 条件放宽配置
type RelaxConf struct {
	DateWidenDays int      `json:",default=3"` // 日期窗口放宽天数
	HotCities     []string `json:",optional"`  // 热门城市池，为空时不放宽城市覆盖
}
