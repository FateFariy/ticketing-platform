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

// TagInput search_programs 模型可见的标签入参
type TagInput struct {
	Kind     enum.TagKind     `json:"kind" jsonschema:"enum=genre,enum=venue,enum=artist" jsonschema_description:"标签维度"`
	Value    string           `json:"value" jsonschema_description:"标签取值，不带修饰词"`
	Polarity enum.TagPolarity `json:"polarity" jsonschema:"enum=include,enum=exclude" jsonschema_description:"极性"`
}

// SearchProgramsInput search_programs 的模型可见入参
type SearchProgramsInput struct {
	Query             string     `json:"query,omitempty" jsonschema_description:"演出名或检索词等自由文本"`
	City              []string   `json:"city,omitempty" jsonschema_description:"城市名数组，可传多个，如[\"上海\",\"北京\"]，命中任一城市即可；本轮未提及则留空"`
	Tags              []TagInput `json:"tags,omitempty" jsonschema_description:"标签条件"`
	DateFrom          string     `json:"dateFrom,omitempty" jsonschema_description:"起始时间，YYYY-MM-DD 或 YYYY-MM-DD HH:mm:ss，也可给相对表述如本周末"`
	DateTo            string     `json:"dateTo,omitempty" jsonschema_description:"截止时间，YYYY-MM-DD 或 YYYY-MM-DD HH:mm:ss，也可给相对表述如本周末"`
	PriceMax          string     `json:"priceMax,omitempty" jsonschema_description:"单张预算上限，元，十进制字符串"`
	UnrestrictedKinds []string   `json:"unrestrictedKinds,omitempty" jsonschema:"enum=genre,enum=venue,enum=artist" jsonschema_description:"用户明确不限的标签维度"`
	ExcludeProgramIds []int64    `json:"excludeProgramIds,omitempty" jsonschema_description:"仅用户明确要求换一批或找类似时填写的本轮排除节目 ID 列表，仅作排除，不改变检索模式"`
	Mode              string     `json:"mode,omitempty" jsonschema:"enum=search,enum=similar" jsonschema_description:"检索模式：search 普通检索（默认），similar 相似推荐"`
}

// SearchProgramsModelView 模型可见视图：模型节目卡、供给调节事实与终答转述依据
type SearchProgramsModelView struct {
	ProgramCards       []*vo.ModelProgramCard `json:"programCards,omitempty"`
	Relaxation         *vo.Relaxation         `json:"relaxation"`                   // 本轮供给调节结果，未触发调节时 steps 为空数组
	DroppedConstraints []enum.Slot            `json:"droppedConstraints,omitempty"` // 终答据此确定性转述被丢弃的约束
}

// SearchProgramsTool 自然语言演出检索：模型入参映射为领域端口入参，结果组装双视图
type SearchProgramsTool struct {
	searcher search.ProgramSearcher
}

var _ Tool[SearchProgramsInput, SearchProgramsModelView] = (*SearchProgramsTool)(nil)

// NewSearchProgramsTool 构造检索工具；检索端口缺失属于装配期错误
func NewSearchProgramsTool(searcher search.ProgramSearcher) *SearchProgramsTool {
	return &SearchProgramsTool{searcher: searcher}
}

// Name 返回工具名
func (t *SearchProgramsTool) Name() string { return searchProgramsToolName }

// Description 返回工具用途说明
func (t *SearchProgramsTool) Description() string {
	return "检索可售演出的节目卡：支持多个城市（命中任一即可）、时间窗、类型/场馆/艺人标签、预算；缺少检索条件或约束无法识别时按全集检索并报告被丢弃的约束；换一批用 excludeProgramIds 排除已展示节目，找类似传 mode=similar 并排除当前节目"
}

// Invoke 执行检索：会话身份取自上下文，模型入参显式映射为领域端口入参
func (t *SearchProgramsTool) Invoke(ctx context.Context, in *SearchProgramsInput) (*ToolOutput, error) {
	conversationId, userId := conversationIdentity(ctx)
	mapper := func(tag TagInput) *vo.TagFilter {
		return &vo.TagFilter{Kind: tag.Kind, Value: utils.Trim(tag.Value), Polarity: tag.Polarity}
	}
	mode := search.NormalizeMode(in.Mode)
	out, err := t.searcher.Search(ctx, &search.SearchInput{
		ConversationId:    conversationId,
		UserId:            userId,
		Query:             utils.Trim(in.Query),
		Cities:            utils.Limit(utils.Distinct(utils.FilterBlank(in.City)), search.MaxQueryCities),
		Tags:              utils.Map(in.Tags, mapper),
		DateFrom:          utils.Trim(in.DateFrom),
		DateTo:            utils.Trim(in.DateTo),
		PriceMax:          utils.Trim(in.PriceMax),
		ExcludeProgramIds: utils.Distinct(in.ExcludeProgramIds),
		UnrestrictedKinds: utils.Map(in.UnrestrictedKinds, func(value string) enum.TagKind { return enum.TagKind(utils.Trim(value)) }),
		Mode:              mode,
	})
	if err != nil {
		return nil, err
	}
	return buildOutput(out, adapter.WorkingMemorySessionFrom(ctx), mode == search.ModeSimilar)
}

// buildOutput 构造双视图：由同一批命中投影事件卡与模型卡，事件侧携带工作记忆与排序解释，模型侧只投影模型节目卡、供给调节事实与终答转述依据；
// 最终展示卡确定后把展示 ID 与条件候选记入本轮会话，并把事件侧 searchedProgramIds 更新为会话累积列表
func buildOutput(out *search.SearchOutput, session *adapter.WorkingMemorySession, similar bool) (*ToolOutput, error) {
	eventCards := make([]*vo.ProgramCard, 0, len(out.Hits))
	modelCards := make([]*vo.ModelProgramCard, 0, len(out.Hits))
	out.Hits = utils.Filter(out.Hits, func(hit *vo.ProgramHit) bool { return len(hit.Categories) > 0 })
	for i, hit := range out.Hits {
		eventCards = append(eventCards, hit.ToCard())
		modelCards = append(modelCards, hit.ToModelCard(out.RankReasons[i].ToRecommendSignals()))
	}
	recordWorkingMemory(session, modelCards, out.WorkingMemory, similar)
	result := &vo.SearchProgramsResult{
		ToolPayload:        vo.ToolPayload{Tool: searchProgramsToolName},
		ProgramCards:       eventCards,
		WorkingMemory:      out.WorkingMemory,
		RankReasons:        out.RankReasons,
		Relaxation:         out.Relaxation,
		DroppedConstraints: utils.NonNil(out.DroppedConstraints),
	}
	modelView := &SearchProgramsModelView{
		ProgramCards:       modelCards,
		Relaxation:         out.Relaxation,
		DroppedConstraints: out.DroppedConstraints,
	}
	return NewToolOutputWithModel(modelView, result)
}

// recordWorkingMemory 在构建最终展示节目卡后记录展示 ID 与持久化条件候选；
// 相似推荐只累计 ID，不改条件；返回会话累积列表供事件侧回传
func recordWorkingMemory(session *adapter.WorkingMemorySession, cards []*vo.ModelProgramCard,
	workingMemory *vo.WorkingMemory, similar bool) {
	if session == nil {
		return
	}
	var conditions *vo.WorkingMemorySpec
	if !similar && workingMemory != nil {
		conditions = &workingMemory.Spec
		conditions.Tags = utils.Filter(conditions.Tags, func(tag *vo.TagCondition) bool {
			return tag.Source != enum.TagSourceMemory && tag.Polarity != enum.TagPolarityExclude
		})
	}
	displayed := utils.Map(cards, func(card *vo.ModelProgramCard) int64 { return card.ProgramId })
	accumulated := session.Record(displayed, conditions)
	if workingMemory != nil {
		workingMemory.SearchedProgramIds = accumulated
	}
}
