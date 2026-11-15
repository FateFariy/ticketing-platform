package tools

import (
	"context"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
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

// SearchProgramsOutput 模型可见视图：节目卡、推荐理由标签、放宽事实与终答转述依据
type SearchProgramsOutput struct {
	ProgramCards       []*vo.ProgramCard         `json:"programCards,omitempty"`
	RecommendReasons   []*search.RecommendReason `json:"recommendReasons,omitempty"`   // 与节目卡同序的推荐理由标签
	Relaxation         *vo.Relaxation            `json:"relaxation"`                   // 本轮供给调节结果，未放宽时 steps 为空数组
	DroppedConstraints []enum.Slot               `json:"droppedConstraints,omitempty"` // 终答据此确定性转述被丢弃的约束
}

// SearchProgramsTool 自然语言演出检索：模型入参映射为领域端口入参，结果组装双视图
type SearchProgramsTool struct {
	searcher search.ProgramSearcher
}

var _ Tool[SearchProgramsInput, SearchProgramsOutput] = (*SearchProgramsTool)(nil)

// NewSearchProgramsTool 构造检索工具；检索端口缺失属于装配期错误
func NewSearchProgramsTool(searcher search.ProgramSearcher) *SearchProgramsTool {
	return &SearchProgramsTool{searcher: searcher}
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
	out, err := t.searcher.Search(ctx, &search.SearchInput{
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

// buildOutput 构造双视图：事件侧携带生效条件与排序解释，模型侧只投影节目卡、推荐理由标签与放宽事实
func buildOutput(out *search.SearchOutput) (*ToolOutput, error) {
	result := &vo.SearchProgramsResult{
		ToolPayload:        vo.ToolPayload{Tool: searchProgramsToolName},
		ProgramCards:       utils.NonNil(out.ProgramCards),
		AppliedSpec:        out.AppliedSpec,
		RankReasons:        out.RankReasons,
		Relaxation:         out.Relaxation,
		DroppedConstraints: utils.NonNil(out.DroppedConstraints),
	}
	view := &SearchProgramsOutput{
		ProgramCards:       out.ProgramCards,
		RecommendReasons:   utils.Map(out.RankReasons, search.ToRecommendation),
		Relaxation:         out.Relaxation,
		DroppedConstraints: out.DroppedConstraints,
	}
	return NewToolOutputWithModel(result, view)
}

// conversationIdentity 从上下文取会话与用户标识，未注入时返回零值（仍可检索）
func conversationIdentity(ctx context.Context) (conversationId string, userId int64) {
	sc, ok := adapter.ConversationContextFrom(ctx)
	if !ok || sc == nil {
		return "", 0
	}
	return sc.ConversationId, sc.UserId
}
