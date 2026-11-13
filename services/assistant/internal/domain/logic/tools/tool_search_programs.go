package tools

import (
	"context"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/search"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// searchProgramsToolName 工具名，与模型发起调用时的函数名一致
const searchProgramsToolName = "search_programs"

// SearchProgramsInput search_programs 的模型可见入参
type SearchProgramsInput struct {
	Query             string        `json:"query,omitempty" jsonschema_description:"演出名或检索词等自由文本"`
	City              string        `json:"city,omitempty" jsonschema_description:"城市名，如上海；本轮未提及则留空"`
	Tags              []vo.TagInput `json:"tags,omitempty" jsonschema_description:"标签条件，kind 取 genre/venue/artist，polarity 取 include/exclude"`
	DateFrom          string        `json:"dateFrom,omitempty" jsonschema_description:"起始时间，YYYY-MM-DD 或 YYYY-MM-DD HH:mm:ss，也可给相对表述如本周末"`
	DateTo            string        `json:"dateTo,omitempty" jsonschema_description:"截止时间，格式同上"`
	PriceMax          string        `json:"priceMax,omitempty" jsonschema_description:"单张预算上限，元，十进制字符串"`
	ExcludeProgramIds []int64       `json:"excludeProgramIds,omitempty" jsonschema_description:"相似推荐时排除当前节目"`
}

// SearchProgramsOutput 模型可见视图：只保留回答用户所需事实，不含生效规格、排序理由与归一标记
type SearchProgramsOutput struct {
	ProgramCards       []*vo.ProgramCard     `json:"programCards,omitempty"`
	FilteredOut        []*vo.FilteredOutCard `json:"filteredOut,omitempty"` // 仅用于解释原因，最多保留模型侧上限条
	Relaxed            []string              `json:"relaxed,omitempty"`
	DroppedConstraints []enum.Slot           `json:"droppedConstraints,omitempty"` // 终答据此确定性转述被丢弃的约束
}

// SearchProgramsToolDeps 检索工具依赖
type SearchProgramsToolDeps struct {
	Search search.ProgramSearcher // search 子包声明的领域能力契约
}

// SearchProgramsTool 自然语言演出检索：模型入参映射为领域端口入参，结果组装双视图
type SearchProgramsTool struct {
	*SearchProgramsToolDeps
}

var _ Tool[SearchProgramsInput, SearchProgramsOutput] = (*SearchProgramsTool)(nil)

// NewSearchProgramsTool 构造检索工具；检索端口缺失属于装配期错误
func NewSearchProgramsTool(deps *SearchProgramsToolDeps) *SearchProgramsTool {
	if deps == nil || deps.Search == nil {
		panic("assistant: search_programs 工具依赖不完整")
	}
	return &SearchProgramsTool{deps}
}

// Name 返回工具名
func (t *SearchProgramsTool) Name() string { return searchProgramsToolName }

// Description 返回工具用途说明
func (t *SearchProgramsTool) Description() string {
	return "检索可售演出的节目卡：支持城市、时间窗、类型/场馆/艺人标签、预算；缺少检索条件或约束无法识别时按全集检索并报告被丢弃的约束；相似推荐时传 excludeProgramIds"
}

// Invoke 执行检索：会话身份取自上下文，模型入参显式映射为领域端口入参
func (t *SearchProgramsTool) Invoke(ctx context.Context, in *SearchProgramsInput) (*ToolOutput, error) {
	if in == nil {
		in = &SearchProgramsInput{}
	}
	conversationId, userId := conversationIdentity(ctx)
	out, err := t.Search.Search(ctx, &vo.SearchInput{
		ConversationId:    conversationId,
		UserId:            userId,
		Query:             in.Query,
		City:              in.City,
		Tags:              in.Tags,
		DateFrom:          in.DateFrom,
		DateTo:            in.DateTo,
		PriceMax:          in.PriceMax,
		ExcludeProgramIds: in.ExcludeProgramIds,
	})
	if err != nil {
		return nil, err
	}
	return buildOutput(out)
}

// buildOutput 构造双视图：事件侧保留全量，模型侧截断过滤明细且不含排序理由与生效规格
func buildOutput(out *vo.SearchOutput) (*ToolOutput, error) {
	result := &vo.ToolResultMessage{
		Tool:               searchProgramsToolName,
		ProgramCards:       out.ProgramCards,
		FilteredOut:        out.FilteredOut,
		AppliedSpec:        out.AppliedSpec,
		RankReasons:        out.RankReasons,
		Relaxed:            out.Relaxed,
		DroppedConstraints: out.DroppedConstraints,
		Normalized:         out.Normalized,
	}
	view := &SearchProgramsOutput{
		ProgramCards:       out.ProgramCards,
		FilteredOut:        out.ModelFilteredOut,
		Relaxed:            out.Relaxed,
		DroppedConstraints: out.DroppedConstraints,
	}
	return NewToolOutputWithModel(result, view)
}

// conversationIdentity 从上下文取会话与用户标识，未注入时返回空串（仍可检索）
func conversationIdentity(ctx context.Context) (conversationId, userId string) {
	sc, ok := adapter.ConversationContextFrom(ctx)
	if !ok || sc == nil {
		return "", ""
	}
	return sc.ConversationId, sc.UserId
}
