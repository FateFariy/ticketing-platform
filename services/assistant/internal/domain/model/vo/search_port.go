package vo

import "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"

// SearchInput 检索推荐端口入参：模型可见条件保留原始文本，时间与金额由领域侧解析
type SearchInput struct {
	ConversationId    string     // 会话 ID，用于读写生效规格基线
	UserId            string     // 用户 ID，用于加载行为信号与记忆偏好
	Query             string     // 演出名或检索词等自由文本
	City              string     // 城市名
	Tags              []TagInput // 标签条件
	DateFrom          string     // 起始时间，支持绝对与相对表述
	DateTo            string     // 截止时间，支持绝对与相对表述
	PriceMax          string     // 单张预算上限，元，十进制字符串
	ExcludeProgramIds []int64    // 相似推荐时排除的节目
}

// SearchOutput 检索推荐端口出参：事件侧全量事实与模型侧截断明细
type SearchOutput struct {
	ProgramCards       []*ProgramCard     // 节目卡
	FilteredOut        []*FilteredOutCard // 过滤明细，事件侧不截断
	ModelFilteredOut   []*FilteredOutCard // 过滤明细，模型侧截断后的副本
	AppliedSpec        *AppliedSpec       // 本轮生效条件
	RankReasons        []*RankReason      // 排序解释，与节目卡同序
	Relaxed            []string           // 已实际应用的放宽维度
	DroppedConstraints []enum.Slot        // 本轮被丢弃的约束槽位
	Normalized         *bool              // nil 未归一；false 归一失败保留原词
}
