package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	assistantlogic "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/search"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/infrastructure/port/agent"
)

const (
	programSearchToolName               = "search_programs"                                                             // 模型发起的工具名
	programSearchArgs                   = `{"city":["上海"],"tags":[{"kind":"genre","value":"话剧","polarity":"include"}]}` // 模型给出的合法工具入参
	programSearchAnswer                 = "为你找到 2 场话剧"                                                                  // 第二轮终答
	programSearchConvId                 = "conv-program-search"                                                         // 用例会话标识
	programSearchUserId           int64 = 92002                                                                         // 用例用户标识
	programSearchMainLimit              = 20                                                                            // 每次下推的检索条数上界
	programSearchFilteredSize           = 25                                                                            // 过滤明细条数，用于断言计数完整与样本截断
	programSearchDescriptionLimit       = 100                                                                           // 节目卡简介按 rune 截断的上限
)

// programSearchNow 用例固定时钟，保证开售与场次判定可复现
var programSearchNow = time.Date(2026, 7, 1, 10, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))

// programSearchFakeQuery 检索端口替身：每次检索返回 2 条可售话剧与 25 条售罄节目
type programSearchFakeQuery struct {
	mu      sync.Mutex
	queries []*vo.ProgramQuery
}

var _ adapter.ProgramQueryClient = (*programSearchFakeQuery)(nil)

func (f *programSearchFakeQuery) SearchPrograms(_ context.Context, q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	f.mu.Lock()
	clone := *q
	f.queries = append(f.queries, &clone)
	f.mu.Unlock()

	hits := []*vo.ProgramHit{programSearchHit(1001), programSearchHit(1002)}
	for i := 0; i < programSearchFilteredSize; i++ {
		soldOut := programSearchHit(int64(2000 + i))
		soldOut.Categories[0].Remain = 0
		hits = append(hits, soldOut)
	}
	return hits, nil
}

func (f *programSearchFakeQuery) ListProgramAttributes(_ context.Context, _ []int64) (map[int64]*vo.ProgramHit, error) {
	return nil, nil
}

func (f *programSearchFakeQuery) GetProgramDetail(_ context.Context, _ int64) (*vo.ProgramHit, error) {
	return nil, nil
}

// calls 返回检索调用次数
func (f *programSearchFakeQuery) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.queries)
}

// programSearchLongDescription 超过 100 rune 的中文简介，用于断言节目卡简介截断
func programSearchLongDescription() string {
	return "《雷雨》是曹禺创作的话剧代表作，" + strings.Repeat("讲述周鲁两家八个人物在一天之内爆发的恩怨纠葛，", 6)
}

// programSearchHit 构造可售节目：上海话剧、已开售、余量充足、场次在固定时钟之后
func programSearchHit(programId int64) *vo.ProgramHit {
	price := common.RequireFromString("180.00")
	showTimeId := programId * 10
	description := fmt.Sprintf("《话剧%d》的简短简介，讲述一段舞台故事。", programId)
	if programId == 1001 {
		description = programSearchLongDescription()
	}
	return &vo.ProgramHit{
		ProgramId:     programId,
		Name:          fmt.Sprintf("话剧%d", programId),
		Description:   description,
		City:          "上海",
		Venue:         "上海大剧院",
		Genres:        []string{"话剧"},
		Artists:       []string{fmt.Sprintf("剧社%d", programId)},
		Listed:        true,
		MinPrice:      &price,
		SaleStartTime: programSearchNow.Add(-24 * time.Hour),
		Categories: []*vo.CategoryItem{{
			CategoryId: programId*10 + 1, Name: "A档", Price: &price, Total: 20, Remain: 5, ShowTimeId: showTimeId,
		}},
		ShowTimes: []*vo.ShowTimeBrief{{
			ShowTimeId: showTimeId,
			ShowTime:   programSearchNow.Add(time.Duration(programId-1000) * 24 * time.Hour),
		}},
	}
}

// programSearchCityQuery 热门城市用例替身：本城无结果，仅热门城市苏州有结果
type programSearchCityQuery struct {
	mu      sync.Mutex
	queries []*vo.ProgramQuery
}

var _ adapter.ProgramQueryClient = (*programSearchCityQuery)(nil)

func (f *programSearchCityQuery) SearchPrograms(_ context.Context, q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	f.mu.Lock()
	clone := *q
	f.queries = append(f.queries, &clone)
	f.mu.Unlock()

	if !slices.Contains(q.Cities, "苏州") {
		return nil, nil
	}
	hit := programSearchHit(1101)
	hit.City = "苏州"
	hit.Venue = "苏州文化艺术中心"
	return []*vo.ProgramHit{hit}, nil
}

func (f *programSearchCityQuery) ListProgramAttributes(_ context.Context, _ []int64) (map[int64]*vo.ProgramHit, error) {
	return nil, nil
}

func (f *programSearchCityQuery) GetProgramDetail(_ context.Context, _ int64) (*vo.ProgramHit, error) {
	return nil, nil
}

// queriesFor 返回指定城市的检索入参
func (f *programSearchCityQuery) queriesFor(city string) []*vo.ProgramQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	var result []*vo.ProgramQuery
	for _, q := range f.queries {
		if slices.Contains(q.Cities, city) {
			result = append(result, q)
		}
	}
	return result
}

// programSearchWorkingMemoryStore 工作记忆会话缓存替身
type programSearchWorkingMemoryStore struct {
	mu   sync.Mutex
	data map[string]*vo.WorkingMemory
}

var _ adapter.WorkingMemoryStore = (*programSearchWorkingMemoryStore)(nil)

func newProgramSearchWorkingMemoryStore() *programSearchWorkingMemoryStore {
	return &programSearchWorkingMemoryStore{data: make(map[string]*vo.WorkingMemory)}
}

func (s *programSearchWorkingMemoryStore) Load(_ context.Context, conversationId string) (*vo.WorkingMemory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data[conversationId], nil
}

func (s *programSearchWorkingMemoryStore) Save(_ context.Context, conversationId string, memory *vo.WorkingMemory) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[conversationId] = memory
	return nil
}

// programSearchRankWeights 与默认配置一致的七项排序权重
func programSearchRankWeights() *search.RankWeights {
	return &search.RankWeights{
		Relevance:    common.RequireFromString("0.35"),
		Favorite:     common.RequireFromString("0.15"),
		History:      common.RequireFromString("0.12"),
		Preference:   common.RequireFromString("0.08"),
		Availability: common.RequireFromString("0.20"),
		Timing:       common.RequireFromString("0.10"),
		Repeat:       common.RequireFromString("0.10"),
	}
}

// programSearchModel 假模型：第一步发起 search_programs 工具调用，第二步产出终答
type programSearchModel struct {
	mu   sync.Mutex
	step int
}

var _ model.BaseModel[*schema.Message] = (*programSearchModel)(nil)

func (m *programSearchModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("program search: 仅使用流式")
}

func (m *programSearchModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	m.step++
	step := m.step
	m.mu.Unlock()

	stream, writer := schema.Pipe[*schema.Message](4)
	go func() {
		defer writer.Close()
		// 工具消息回灌后会再次进入本方法，步数大于 1 即产出纯文本终答
		if step > 1 {
			writer.Send(schema.AssistantMessage(programSearchAnswer, nil), nil)
			return
		}
		index := 0
		writer.Send(&schema.Message{
			Role: schema.Assistant,
			ToolCalls: []schema.ToolCall{{
				Index:    &index,
				ID:       "call_search_1",
				Type:     "function",
				Function: schema.FunctionCall{Name: programSearchToolName, Arguments: programSearchArgs},
			}},
		}, nil)
	}()
	return stream, nil
}

// programSearchEmitter 按序收集整轮事件帧的发射口
type programSearchEmitter struct {
	mu   sync.Mutex
	list []vo.Event
}

var _ adapter.Emitter = (*programSearchEmitter)(nil)

func (e *programSearchEmitter) Emit(_ context.Context, event vo.Event) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.list = append(e.list, event)
	return nil
}

// events 返回按序记录的帧副本
func (e *programSearchEmitter) events() []vo.Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]vo.Event(nil), e.list...)
}

// names 返回按序记录的帧名
func (e *programSearchEmitter) names() []string {
	events := e.events()
	names := make([]string, 0, len(events))
	for _, event := range events {
		names = append(names, event.Name())
	}
	return names
}

// indexOf 返回首个命中帧名的下标，未命中返回 -1
func (e *programSearchEmitter) indexOf(name string) int {
	for i, n := range e.names() {
		if n == name {
			return i
		}
	}
	return -1
}

// countOf 统计指定帧名的出现次数
func (e *programSearchEmitter) countOf(name string) int {
	count := 0
	for _, n := range e.names() {
		if n == name {
			count++
		}
	}
	return count
}

// newProgramSearchTool 组装真实检索工具，端口与行为信号来源全部为 fake
func newProgramSearchTool(query adapter.ProgramQueryClient, hotCities []string) *tools.SearchProgramsTool {
	orchestrator := search.NewOrchestrator(
		query,
		search.NewSignalLoader(nil, nil, 0),
		nil,
		nil,
		programSearchRankWeights(),
		func() time.Time { return programSearchNow },
		3,
		hotCities,
		programSearchMainLimit,
		50,
		3,
	)
	return tools.NewSearchProgramsTool(orchestrator)
}

// newProgramSearchRunner 用真实运行器装配真实检索工具与发起工具调用的假模型
func newProgramSearchRunner(t *testing.T, query adapter.ProgramQueryClient, hotCities []string) *agent.EinoRunner {
	t.Helper()
	runner, err := agent.NewEinoRunner(&agent.EinoRunnerConfig{
		Model:       &programSearchModel{},
		Instruction: "系统提示",
		MaxStep:     6,
		NewId:       func() string { return "msg_program_search" },
	}, agent.WithTools[tools.SearchProgramsInput, tools.SearchProgramsOutput](newProgramSearchTool(query, hotCities)))
	if err != nil {
		t.Fatalf("构造运行器失败: %v", err)
	}
	return runner
}

// programSearchLogicFixture 整轮用例装配：真实运行器 + 真实检索工具 + 内存仓储
type programSearchLogicFixture struct {
	logic  assistantlogic.AssistantLogic
	frames *programSearchEmitter
	turns  *lifecycleTurnRepo
	runs   *lifecycleRunRepo
	query  *programSearchFakeQuery
}

// newProgramSearchLogicFixture 复用生命周期用例的内存仓储与中止信号，仅替换模型与工具
func newProgramSearchLogicFixture(t *testing.T) *programSearchLogicFixture {
	t.Helper()
	turns := newLifecycleTurnRepo()
	runs := newLifecycleRunRepo()
	query := &programSearchFakeQuery{}

	var counter int64
	logic := assistantlogic.NewAssistantLogic(
		newLifecycleConversationRepo(),
		turns,
		runs,
		assistantlogic.NewRunRegistry(lifecycleAbortSignal{}),
		newProgramSearchRunner(t, query, nil),
		nil,
		nil,
		time.Minute,
		time.Minute,
		0,
		72*time.Hour,
		30*time.Minute,
		newProgramSearchWorkingMemoryStore(),
		"owner-program-search",
		func() time.Time { return programSearchNow },
		func() string { return fmt.Sprintf("ps-%d", atomic.AddInt64(&counter, 1)) },
	)
	return &programSearchLogicFixture{
		logic:  logic,
		frames: &programSearchEmitter{},
		turns:  turns,
		runs:   runs,
		query:  query,
	}
}

// TestProgramSearchRoundTripFrames 验证真实运行器 + 真实检索工具 + fake 端口下的单轮帧序与 tool.result 载荷
func TestProgramSearchRoundTripFrames(t *testing.T) {
	query := &programSearchFakeQuery{}
	runner := newProgramSearchRunner(t, query, nil)

	// 会话与用户身份只从 ctx 注入；运行器自身只追加记忆块与事件发射口
	ctx := adapter.WithConversationContext(context.Background(), &adapter.ConversationContext{
		ConversationId: programSearchConvId,
		UserId:         programSearchUserId,
	})
	emitter := &programSearchEmitter{}

	result, err := runner.AgentRun(ctx, &vo.RunInput{Message: "想在上海看话剧，2 张"}, emitter)
	if err != nil {
		t.Fatalf("单轮生成失败: %v", err)
	}

	names := emitter.names()
	t.Logf("实际帧序: %v", names)
	if result.Steps != 2 {
		t.Fatalf("应经历工具调用与终答两步，实际 %d 步，帧序: %v", result.Steps, names)
	}

	// 工具调用帧与 tool.result 帧：参数帧紧接开始帧，结果帧紧接结束帧
	startIdx := emitter.indexOf("TOOL_CALL_START")
	argsIdx := emitter.indexOf("TOOL_CALL_ARGS")
	endIdx := emitter.indexOf("TOOL_CALL_END")
	resultIdx := emitter.indexOf("CUSTOM")
	if startIdx < 0 || argsIdx != startIdx+1 || endIdx <= argsIdx || resultIdx != endIdx+1 {
		t.Fatalf("期望 TOOL_CALL_START → TOOL_CALL_ARGS → TOOL_CALL_END → CUSTOM(tool.result)，实际: %v", names)
	}
	if emitter.countOf("TOOL_CALL_START") != 1 || emitter.countOf("TOOL_CALL_END") != 1 || emitter.countOf("CUSTOM") != 1 {
		t.Fatalf("工具帧必须成对且唯一，实际: %v", names)
	}

	events := emitter.events()
	start, ok := events[startIdx].(*vo.ToolCallStart)
	if !ok || start.ToolName != programSearchToolName {
		t.Fatalf("工具调用开始帧的工具名不符: %+v", events[startIdx])
	}

	// tool.result 必须在最终文本增量之前
	lastTextIdx := -1
	for i, name := range names {
		if name == "TEXT_MESSAGE_CONTENT" {
			lastTextIdx = i
		}
	}
	if lastTextIdx < 0 || lastTextIdx < resultIdx {
		t.Fatalf("最终文本增量必须晚于 tool.result，实际: %v", names)
	}

	toolResult, ok := events[resultIdx].(*vo.ToolResult)
	if !ok || toolResult.EventName != "tool.result" {
		t.Fatalf("结果帧必须为 tool.result，实际: %+v", events[resultIdx])
	}
	value, ok := toolResult.Value.(*vo.SearchProgramsResult)
	if !ok || value == nil {
		t.Fatalf("工具结果载荷类型不符: %T", toolResult.Value)
	}
	if value.Tool != programSearchToolName {
		t.Fatalf("工具结果帧的工具名不符: %q", value.Tool)
	}
	if len(value.ProgramCards) != 2 {
		t.Fatalf("节目卡应为 2 张，实际 %d 张: %+v", len(value.ProgramCards), value.ProgramCards)
	}
	if value.WorkingMemory == nil || !slices.Equal(value.WorkingMemory.Spec.City, []string{"上海"}) {
		t.Fatalf("生效规格必须回传城市上海: %+v", value.WorkingMemory)
	}
	if len(value.RankReasons) != len(value.ProgramCards) {
		t.Fatalf("排序理由必须与节目卡一一对应，实际 %d 条理由 / %d 张卡", len(value.RankReasons), len(value.ProgramCards))
	}
	for i, card := range value.ProgramCards {
		if card == nil || value.RankReasons[i].ProgramId != card.ProgramId {
			t.Fatalf("排序理由与节目卡顺序不一致: 第 %d 张卡 %+v，理由 %+v", i, card, value.RankReasons[i])
		}
	}

	// 每张节目卡携带非空简介，且按 rune 计数不超过截断上限加一个省略号
	for i, card := range value.ProgramCards {
		if card.Description == "" {
			t.Fatalf("第 %d 张节目卡简介不得为空: %+v", i, card)
		}
		if n := len([]rune(card.Description)); n > programSearchDescriptionLimit+1 {
			t.Fatalf("第 %d 张节目卡简介不得超过 %d rune，实际 %d rune: %q",
				i, programSearchDescriptionLimit+1, n, card.Description)
		}
	}
	// 源简介超过 100 rune 的节目应保留前 100 rune 并追加省略号
	longDescriptionRunes := []rune(programSearchLongDescription())
	if len(longDescriptionRunes) <= programSearchDescriptionLimit {
		t.Fatalf("用例源简介必须超过 %d rune，实际 %d rune", programSearchDescriptionLimit, len(longDescriptionRunes))
	}
	wantLongDescription := string(longDescriptionRunes[:programSearchDescriptionLimit]) + "…"
	longDescriptionCardFound := false
	for _, card := range value.ProgramCards {
		if card.ProgramId != 1001 {
			continue
		}
		longDescriptionCardFound = true
		if card.Description != wantLongDescription {
			t.Fatalf("1001 节目卡简介截断不符：期望 %q，实际 %q", wantLongDescription, card.Description)
		}
	}
	if !longDescriptionCardFound {
		t.Fatalf("节目卡应包含 1001: %+v", value.ProgramCards)
	}

	// 模型视图与 tool.result 出自同一批命中：条数与共享字段一致，各自只携带本视图字段
	viewQuery := &programSearchFakeQuery{}
	viewOutput, err := newProgramSearchTool(viewQuery, nil).Invoke(ctx, &tools.SearchProgramsInput{
		City: []string{"上海"},
		Tags: []tools.TagInput{{Kind: enum.TagKindGenre, Value: "话剧", Polarity: enum.TagPolarityInclude}},
	})
	if err != nil {
		t.Fatalf("构造模型视图的检索失败: %v", err)
	}
	var modelView tools.SearchProgramsOutput
	if err := json.Unmarshal([]byte(viewOutput.ModelView), &modelView); err != nil {
		t.Fatalf("模型视图反序列化失败: %v", err)
	}
	viewResult, ok := viewOutput.Result.(*vo.SearchProgramsResult)
	if !ok || viewResult == nil {
		t.Fatalf("工具结果载荷类型不符: %T", viewOutput.Result)
	}
	if len(modelView.ProgramCards) != len(viewResult.ProgramCards) {
		t.Fatalf("两视图条数不一致：模型 %d 张，事件 %d 张", len(modelView.ProgramCards), len(viewResult.ProgramCards))
	}
	for i, modelCard := range modelView.ProgramCards {
		eventCard := viewResult.ProgramCards[i]
		if modelCard.ProgramId != eventCard.ProgramId || modelCard.Title != eventCard.Title ||
			modelCard.Description != eventCard.Description || modelCard.City != eventCard.City ||
			modelCard.Venue != eventCard.Venue || modelCard.ShowTime != eventCard.ShowTime ||
			modelCard.HasRemain != eventCard.HasRemain {
			t.Fatalf("第 %d 张卡的两视图共享字段不一致：模型 %+v，事件 %+v", i, modelCard, eventCard)
		}
		if want := fmt.Sprintf("/programs/%d", eventCard.ProgramId); eventCard.DeepLink != want {
			t.Fatalf("第 %d 张事件卡深链应为 %s，实际 %s", i, want, eventCard.DeepLink)
		}
		if want := []string{fmt.Sprintf("剧社%d", eventCard.ProgramId)}; !slices.Equal(modelCard.Artists, want) {
			t.Fatalf("第 %d 张模型卡艺人取值不符: got %v want %v", i, modelCard.Artists, want)
		}
		if want := []string{"话剧"}; !slices.Equal(modelCard.Genres, want) || !slices.Equal(eventCard.Genres, want) {
			t.Fatalf("第 %d 张卡 genres 应同源: model=%v event=%v want=%v", i, modelCard.Genres, eventCard.Genres, want)
		}
		if modelCard.RecommendSignals == nil {
			t.Fatalf("第 %d 张模型卡必须下发 recommendSignals 而非缺失", i)
		}
	}
	eventCardsJson, err := json.Marshal(viewResult.ProgramCards)
	if err != nil {
		t.Fatalf("序列化 tool.result 节目卡失败: %v", err)
	}
	for _, forbidden := range []string{"artists", "recommendSignals"} {
		if strings.Contains(string(eventCardsJson), forbidden) {
			t.Fatalf("事件节目卡不应包含模型字段 %s: %s", forbidden, eventCardsJson)
		}
	}
	for _, forbidden := range []string{"recommendReasons", "categoryId", "deepLink"} {
		if strings.Contains(viewOutput.ModelView, forbidden) {
			t.Fatalf("模型视图不应包含 %s: %s", forbidden, viewOutput.ModelView)
		}
	}

	if len(value.Relaxation.Steps) != 1 || value.Relaxation.Steps[0].Dim != "genre_preference" ||
		value.Relaxation.Steps[0].Before != 2 || value.Relaxation.Steps[0].After != 2 {
		t.Fatalf("放宽事实应只记录类型偏好一步: %+v", value.Relaxation)
	}
	if value.Relaxation.Threshold != 3 || value.Relaxation.Outcome != search.RelaxOutcomeExhausted {
		t.Fatalf("翻倍与放宽后仍不足 3 条应为 exhausted: %+v", value.Relaxation)
	}

	// 终答非空且主检索经历初始、翻倍与一次放宽
	if result.FinalText == "" || !strings.Contains(result.FinalText, programSearchAnswer) {
		t.Fatalf("终答应为第二轮文本 %q，实际 %q", programSearchAnswer, result.FinalText)
	}
	if got := query.calls(); got != 3 {
		t.Fatalf("检索应为初始、翻倍与放宽共 3 次，实际 %d 次", got)
	}
}

// TestProgramSearchNeighborCityRelaxation 验证本城无结果时放宽到配置的热门城市，生效城市仍为本城
func TestProgramSearchNeighborCityRelaxation(t *testing.T) {
	query := &programSearchCityQuery{}
	runner := newProgramSearchRunner(t, query, []string{"苏州"})

	ctx := adapter.WithConversationContext(context.Background(), &adapter.ConversationContext{
		ConversationId: "conv-city-ring",
		UserId:         programSearchUserId,
	})
	emitter := &programSearchEmitter{}

	result, err := runner.AgentRun(ctx, &vo.RunInput{Message: "想在上海看话剧"}, emitter)
	if err != nil {
		t.Fatalf("单轮生成失败: %v", err)
	}
	if result.FinalText == "" {
		t.Fatal("终答不得为空")
	}

	events := emitter.events()
	resultIdx := emitter.indexOf("CUSTOM")
	if resultIdx < 0 {
		t.Fatalf("缺少 tool.result 帧: %v", emitter.names())
	}
	toolResult, ok := events[resultIdx].(*vo.ToolResult)
	if !ok {
		t.Fatalf("结果帧必须为 tool.result，实际: %+v", events[resultIdx])
	}
	value, ok := toolResult.Value.(*vo.SearchProgramsResult)
	if !ok || value == nil {
		t.Fatalf("工具结果载荷类型不符: %T", toolResult.Value)
	}
	if len(value.ProgramCards) != 1 || value.ProgramCards[0].City != "苏州" {
		t.Fatalf("应返回热门城市节目，实际 %+v", value.ProgramCards)
	}
	if len(value.Relaxation.Steps) != 2 ||
		value.Relaxation.Steps[0].Dim != "genre_preference" || value.Relaxation.Steps[1].Dim != "hot_cities" {
		t.Fatalf("放宽步骤应依次为类型偏好与热门城市，实际 %+v", value.Relaxation.Steps)
	}
	if !slices.Equal(value.Relaxation.Steps[1].Cities, []string{"上海", "苏州"}) {
		t.Fatalf("热门城市步骤应记录原城市在前的城市集合，实际 %+v", value.Relaxation.Steps[1])
	}
	if value.Relaxation.Outcome != search.RelaxOutcomeExhausted {
		t.Fatalf("放宽后仍不足阈值应为 exhausted，实际 %q", value.Relaxation.Outcome)
	}
	if value.WorkingMemory == nil || !slices.Equal(value.WorkingMemory.Spec.City, []string{"上海"}) {
		t.Fatalf("生效城市应保持本城上海，实际 %+v", value.WorkingMemory)
	}
	if len(query.queriesFor("苏州")) == 0 {
		t.Fatalf("应对热门城市苏州发起检索，实际检索城市: %+v", query.queries)
	}
}

// programSearchThresholdQuery 阈值放宽用例替身：带类型标签时只有 2 条，去掉类型标签后有 3 条
type programSearchThresholdQuery struct {
	mu      sync.Mutex
	queries []*vo.ProgramQuery
}

var _ adapter.ProgramQueryClient = (*programSearchThresholdQuery)(nil)

func (f *programSearchThresholdQuery) SearchPrograms(_ context.Context, q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	f.mu.Lock()
	clone := *q
	f.queries = append(f.queries, &clone)
	f.mu.Unlock()

	if len(q.IncludeTags) > 0 {
		return []*vo.ProgramHit{programSearchHit(1001), programSearchHit(1002)}, nil
	}
	return []*vo.ProgramHit{programSearchHit(1001), programSearchHit(1002), programSearchHit(1003)}, nil
}

func (f *programSearchThresholdQuery) ListProgramAttributes(_ context.Context, _ []int64) (map[int64]*vo.ProgramHit, error) {
	return nil, nil
}

func (f *programSearchThresholdQuery) GetProgramDetail(_ context.Context, _ int64) (*vo.ProgramHit, error) {
	return nil, nil
}

// calls 返回检索调用次数
func (f *programSearchThresholdQuery) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.queries)
}

// TestProgramSearchThresholdRelaxStops 验证放宽后达到阈值即停，帧序与 tool.result 的放宽事实一致
func TestProgramSearchThresholdRelaxStops(t *testing.T) {
	query := &programSearchThresholdQuery{}
	runner := newProgramSearchRunner(t, query, nil)

	ctx := adapter.WithConversationContext(context.Background(), &adapter.ConversationContext{
		ConversationId: "conv-threshold-stop",
		UserId:         programSearchUserId,
	})
	emitter := &programSearchEmitter{}

	result, err := runner.AgentRun(ctx, &vo.RunInput{Message: "想在上海看话剧"}, emitter)
	if err != nil {
		t.Fatalf("单轮生成失败: %v", err)
	}
	if result.FinalText == "" {
		t.Fatal("终答不得为空")
	}

	// 帧序：TOOL_CALL_START → ARGS → END → CUSTOM(tool.result)，且 tool.result 早于文本增量
	names := emitter.names()
	startIdx := emitter.indexOf("TOOL_CALL_START")
	argsIdx := emitter.indexOf("TOOL_CALL_ARGS")
	endIdx := emitter.indexOf("TOOL_CALL_END")
	resultIdx := emitter.indexOf("CUSTOM")
	if startIdx < 0 || argsIdx != startIdx+1 || endIdx != argsIdx+1 || resultIdx != endIdx+1 {
		t.Fatalf("期望 TOOL_CALL_START → TOOL_CALL_ARGS → TOOL_CALL_END → CUSTOM(tool.result)，实际: %v", names)
	}
	if emitter.countOf("TOOL_CALL_START") != 1 || emitter.countOf("CUSTOM") != 1 {
		t.Fatalf("工具帧必须成对且唯一，实际: %v", names)
	}
	lastTextIdx := -1
	for i, name := range names {
		if name == "TEXT_MESSAGE_CONTENT" {
			lastTextIdx = i
		}
	}
	if lastTextIdx < 0 || lastTextIdx < resultIdx {
		t.Fatalf("最终文本增量必须晚于 tool.result，实际: %v", names)
	}

	events := emitter.events()
	toolResult, ok := events[resultIdx].(*vo.ToolResult)
	if !ok || toolResult.EventName != "tool.result" {
		t.Fatalf("结果帧必须为 tool.result，实际: %+v", events[resultIdx])
	}
	value, ok := toolResult.Value.(*vo.SearchProgramsResult)
	if !ok || value == nil {
		t.Fatalf("工具结果载荷类型不符: %T", toolResult.Value)
	}
	if len(value.ProgramCards) != 3 {
		t.Fatalf("放宽后达到阈值应返回 3 张节目卡，实际 %d 张", len(value.ProgramCards))
	}
	relaxation := value.Relaxation
	if relaxation == nil || relaxation.Threshold != 3 || relaxation.Outcome != search.RelaxOutcomeMet {
		t.Fatalf("放宽事实应为达到阈值: %+v", relaxation)
	}
	if len(relaxation.Steps) != 1 || relaxation.Steps[0].Dim != "genre_preference" ||
		relaxation.Steps[0].Before != 2 || relaxation.Steps[0].After != 3 {
		t.Fatalf("应只记录使结果达到阈值的类型放宽步骤: %+v", relaxation.Steps)
	}
	if got := query.calls(); got != 3 {
		t.Fatalf("检索应为初始、翻倍与一次放宽共 3 次，实际 %d 次", got)
	}
}

// TestProgramSearchFullRoundFrames 验证一整轮生命周期帧序：首帧快照 → 工具帧 → tool.result → 终答 → 唯一收口帧
func TestProgramSearchFullRoundFrames(t *testing.T) {
	fixture := newProgramSearchLogicFixture(t)
	const question = "想在上海看话剧，2 张"

	if err := fixture.logic.Run(context.Background(), fixture.frames, programSearchUserId, question); err != nil {
		t.Fatalf("单轮执行失败: %v", err)
	}

	names := fixture.frames.names()
	t.Logf("实际帧序: %v", names)
	if len(names) < 10 {
		t.Fatalf("帧数不足: %v", names)
	}
	if names[0] != "RUN_STARTED" || names[1] != "STATE_SNAPSHOT" {
		t.Fatalf("首帧必须为 RUN_STARTED → STATE_SNAPSHOT，实际: %v", names)
	}

	// 工具帧：快照之后完整出现 START → ARGS → END，tool.result 紧随 END
	startIdx := fixture.frames.indexOf("TOOL_CALL_START")
	argsIdx := fixture.frames.indexOf("TOOL_CALL_ARGS")
	endIdx := fixture.frames.indexOf("TOOL_CALL_END")
	resultIdx := fixture.frames.indexOf("CUSTOM")
	if startIdx <= 1 || argsIdx != startIdx+1 || endIdx != argsIdx+1 || resultIdx != endIdx+1 {
		t.Fatalf("期望 STATE_SNAPSHOT → TOOL_CALL_START → TOOL_CALL_ARGS → TOOL_CALL_END → CUSTOM(tool.result)，实际: %v", names)
	}
	if fixture.frames.countOf("TOOL_CALL_START") != 1 || fixture.frames.countOf("TOOL_CALL_ARGS") != 1 ||
		fixture.frames.countOf("TOOL_CALL_END") != 1 || fixture.frames.countOf("CUSTOM") != 1 {
		t.Fatalf("工具帧必须成对且唯一，实际: %v", names)
	}

	// 文本帧整体晚于 tool.result；两者之间只允许观测层补发的状态快照
	textStartIdx := fixture.frames.indexOf("TEXT_MESSAGE_START")
	textEndIdx := fixture.frames.indexOf("TEXT_MESSAGE_END")
	if textStartIdx <= resultIdx || textEndIdx <= textStartIdx {
		t.Fatalf("文本帧必须整体晚于 tool.result，实际: %v", names)
	}
	for i := resultIdx + 1; i < textStartIdx; i++ {
		if names[i] != "STATE_SNAPSHOT" {
			t.Fatalf("tool.result 与文本消息之间只允许状态快照，实际: %v", names)
		}
	}
	lastContentIdx := -1
	for i, name := range names {
		if name == "TEXT_MESSAGE_CONTENT" {
			lastContentIdx = i
		}
	}
	if lastContentIdx <= textStartIdx || lastContentIdx >= textEndIdx {
		t.Fatalf("文本消息必须按 START → CONTENT → END 排列，实际: %v", names)
	}
	if fixture.frames.countOf("TEXT_MESSAGE_START") != 1 || fixture.frames.countOf("TEXT_MESSAGE_END") != 1 {
		t.Fatalf("文本消息帧必须唯一，实际: %v", names)
	}

	// 收口帧：文本结束之后恰好一个 RUN_FINISHED
	if textEndIdx >= len(names)-1 {
		t.Fatalf("文本结束帧必须早于收口帧，实际: %v", names)
	}
	if names[len(names)-1] != "RUN_FINISHED" {
		t.Fatalf("正常生成应收口为 RUN_FINISHED，实际: %v", names)
	}
	if got := fixture.frames.countOf("RUN_FINISHED") + fixture.frames.countOf("RUN_ERROR"); got != 1 {
		t.Fatalf("整轮只允许一个收口帧，实际 %d 个: %v", got, names)
	}

	// tool.result 载荷：与既有运行器用例保持同一套断言
	events := fixture.frames.events()
	toolResult, ok := events[resultIdx].(*vo.ToolResult)
	if !ok || toolResult.EventName != "tool.result" {
		t.Fatalf("结果帧必须为 tool.result，实际: %+v", events[resultIdx])
	}
	value, ok := toolResult.Value.(*vo.SearchProgramsResult)
	if !ok || value == nil {
		t.Fatalf("工具结果载荷类型不符: %T", toolResult.Value)
	}
	if value.Tool != programSearchToolName {
		t.Fatalf("工具结果帧的工具名不符: %q", value.Tool)
	}
	if len(value.ProgramCards) != 2 {
		t.Fatalf("节目卡应为 2 张，实际 %d 张: %+v", len(value.ProgramCards), value.ProgramCards)
	}
	if value.WorkingMemory == nil || !slices.Equal(value.WorkingMemory.Spec.City, []string{"上海"}) {
		t.Fatalf("生效规格必须回传城市上海: %+v", value.WorkingMemory)
	}
	if len(value.RankReasons) != len(value.ProgramCards) {
		t.Fatalf("排序理由必须与节目卡一一对应，实际 %d 条理由 / %d 张卡", len(value.RankReasons), len(value.ProgramCards))
	}
	for i, card := range value.ProgramCards {
		if card == nil || value.RankReasons[i].ProgramId != card.ProgramId {
			t.Fatalf("排序理由与节目卡顺序不一致: 第 %d 张卡 %+v，理由 %+v", i, card, value.RankReasons[i])
		}
	}
	if value.Relaxation == nil || len(value.Relaxation.Steps) != 1 ||
		value.Relaxation.Steps[0].Dim != "genre_preference" {
		t.Fatalf("翻倍与放宽后仍不足阈值时应记录类型偏好步骤: %+v", value.Relaxation)
	}
	if value.Relaxation.Threshold != 3 || value.Relaxation.Outcome != search.RelaxOutcomeExhausted {
		t.Fatalf("阈值与结果状态不符: %+v", value.Relaxation)
	}
	if got := fixture.query.calls(); got != 3 {
		t.Fatalf("检索应为初始、翻倍与放宽共 3 次，实际 %d 次", got)
	}

	// 内存仓储：本轮已完成且终答、步数与问答对一致
	run := fixture.runs.last()
	if run == nil || run.Status != enum.RunStatusFinished {
		t.Fatalf("轮次终态必须为 finished，实际: %+v", run)
	}
	if run.FinalText == nil || strings.TrimSpace(*run.FinalText) == "" {
		t.Fatalf("轮次终答不得为空: %+v", run.FinalText)
	}
	if !strings.Contains(*run.FinalText, programSearchAnswer) {
		t.Fatalf("轮次终答应为第二轮文本 %q，实际 %q", programSearchAnswer, *run.FinalText)
	}
	if run.Steps != 2 {
		t.Fatalf("步数必须为实际模型调用次数 2，实际 %d", run.Steps)
	}
	list := fixture.turns.snapshot(run.ConversationId)
	if len(list) != 1 {
		t.Fatalf("期望一轮问答，实际 %d 轮", len(list))
	}
	if list[0].Question != question || list[0].Answer != *run.FinalText {
		t.Fatalf("问答对与终答不一致: %+v", list[0])
	}
}
