package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	assistantlogic "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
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

// snapshot 返回指定会话已提交的工作记忆
func (s *programSearchWorkingMemoryStore) snapshot(conversationId string) *vo.WorkingMemory {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data[conversationId]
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
	mu     sync.Mutex
	step   int
	answer string // 第二部终答文本，为空时取默认终答
}

var _ model.BaseModel[*schema.Message] = (*programSearchModel)(nil)

func (m *programSearchModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("program search: 仅使用流式")
}

func (m *programSearchModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	m.step++
	step := m.step
	answer := m.answer
	m.mu.Unlock()

	stream, writer := schema.Pipe[*schema.Message](4)
	go func() {
		defer writer.Close()
		// 工具消息回灌后会再次进入本方法，步数大于 1 即产出纯文本终答
		if step > 1 {
			if answer == "" {
				answer = programSearchAnswer
			}
			writer.Send(schema.AssistantMessage(answer, nil), nil)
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

// newProgramSearchRunnerWithModel 用指定模型装配真实运行器与真实检索工具
func newProgramSearchRunnerWithModel(t *testing.T, chatModel model.BaseModel[*schema.Message],
	query adapter.ProgramQueryClient, hotCities []string) *agent.EinoRunner {
	t.Helper()
	runner, err := agent.NewEinoRunner(&agent.EinoRunnerConfig{
		Model:       chatModel,
		Instruction: "系统提示",
		MaxStep:     6,
		NewId:       func() string { return "msg_program_search" },
	}, agent.WithTools[tools.SearchProgramsInput, tools.SearchProgramsModelView](newProgramSearchTool(query, hotCities)))
	if err != nil {
		t.Fatalf("构造运行器失败: %v", err)
	}
	return runner
}

// newProgramSearchRunner 用真实运行器装配真实检索工具与发起工具调用的假模型
func newProgramSearchRunner(t *testing.T, query adapter.ProgramQueryClient, hotCities []string) *agent.EinoRunner {
	t.Helper()
	return newProgramSearchRunnerWithModel(t, &programSearchModel{}, query, hotCities)
}

// programSearchLogicFixture 整轮用例装配：真实运行器 + 真实检索工具 + 内存仓储
type programSearchLogicFixture struct {
	logic         assistantlogic.AssistantLogic
	frames        *programSearchEmitter
	turns         *lifecycleTurnRepo
	runs          *lifecycleRunRepo
	query         *programSearchFakeQuery
	workingMemory *programSearchWorkingMemoryStore
}

// newProgramSearchLogicFixtureWithRunner 用指定生成端口装配整轮用例
func newProgramSearchLogicFixtureWithRunner(t *testing.T, runner adapter.AgentRunner) *programSearchLogicFixture {
	t.Helper()
	turns := newLifecycleTurnRepo()
	runs := newLifecycleRunRepo()
	workingMemory := newProgramSearchWorkingMemoryStore()

	var counter int64
	logic := assistantlogic.NewAssistantLogic(
		newLifecycleConversationRepo(),
		turns,
		runs,
		runner,
		nil,
		nil,
		time.Minute,
		time.Minute,
		0,
		72*time.Hour,
		30*time.Minute,
		workingMemory,
		"owner-program-search",
		func() time.Time { return programSearchNow },
		func() string { return fmt.Sprintf("ps-%d", atomic.AddInt64(&counter, 1)) },
	)
	return &programSearchLogicFixture{
		logic:         logic,
		frames:        &programSearchEmitter{},
		turns:         turns,
		runs:          runs,
		workingMemory: workingMemory,
	}
}

// newProgramSearchLogicFixture 复用生命周期用例的内存仓储，仅替换模型与工具
func newProgramSearchLogicFixture(t *testing.T) *programSearchLogicFixture {
	t.Helper()
	query := &programSearchFakeQuery{}
	fixture := newProgramSearchLogicFixtureWithRunner(t, newProgramSearchRunner(t, query, nil))
	fixture.query = query
	return fixture
}

// TestProgramSearchRoundTripFrames 验证真实运行器 + 真实检索工具 + fake 端口下的单轮帧序与 TOOL_CALL_RESULT 结果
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

	// 工具调用帧与结果帧：参数帧紧接开始帧，结果帧紧接结束帧
	startIdx := emitter.indexOf("TOOL_CALL_START")
	argsIdx := emitter.indexOf("TOOL_CALL_ARGS")
	endIdx := emitter.indexOf("TOOL_CALL_END")
	resultIdx := emitter.indexOf("TOOL_CALL_RESULT")
	if startIdx < 0 || argsIdx != startIdx+1 || endIdx <= argsIdx || resultIdx != endIdx+1 {
		t.Fatalf("期望 TOOL_CALL_START → TOOL_CALL_ARGS → TOOL_CALL_END → TOOL_CALL_RESULT，实际: %v", names)
	}
	if emitter.countOf("TOOL_CALL_START") != 1 || emitter.countOf("TOOL_CALL_END") != 1 || emitter.countOf("TOOL_CALL_RESULT") != 1 {
		t.Fatalf("工具帧必须成对且唯一，实际: %v", names)
	}

	events := emitter.events()
	start, ok := events[startIdx].(*vo.ToolCallStart)
	if !ok || start.ToolCallName != programSearchToolName || start.ToolCallId == "" {
		t.Fatalf("工具调用开始帧字段不符: %+v", events[startIdx])
	}

	// TOOL_CALL_RESULT 必须在最终文本增量之前
	lastTextIdx := -1
	for i, name := range names {
		if name == "TEXT_MESSAGE_CONTENT" {
			lastTextIdx = i
		}
	}
	if lastTextIdx < 0 || lastTextIdx < resultIdx {
		t.Fatalf("最终文本增量必须晚于 TOOL_CALL_RESULT，实际: %v", names)
	}

	toolResult, ok := events[resultIdx].(*vo.ToolCallResult)
	if !ok {
		t.Fatalf("结果帧必须为 TOOL_CALL_RESULT，实际: %+v", events[resultIdx])
	}
	if toolResult.ToolCallId != start.ToolCallId {
		t.Fatalf("结果帧 toolCallId 必须与开始帧一致: got %q want %q", toolResult.ToolCallId, start.ToolCallId)
	}
	var value vo.SearchProgramsResult
	if err := json.Unmarshal([]byte(toolResult.Content), &value); err != nil {
		t.Fatalf("TOOL_CALL_RESULT.content 应为结果 JSON: %v", err)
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

	// 模型视图与 TOOL_CALL_RESULT 出自同一批命中：条数与共享字段一致，各自只携带本视图字段
	viewQuery := &programSearchFakeQuery{}
	viewOutput, err := newProgramSearchTool(viewQuery, nil).Invoke(ctx, &tools.SearchProgramsInput{
		City: []string{"上海"},
		Tags: []tools.TagInput{{Kind: enum.TagKindGenre, Value: "话剧", Polarity: enum.TagPolarityInclude}},
	})
	if err != nil {
		t.Fatalf("构造模型视图的检索失败: %v", err)
	}
	var modelView tools.SearchProgramsModelView
	if err := json.Unmarshal([]byte(viewOutput.ModelView), &modelView); err != nil {
		t.Fatalf("模型视图反序列化失败: %v", err)
	}
	viewResult, ok := viewOutput.Result.(*vo.SearchProgramsResult)
	if !ok || viewResult == nil {
		t.Fatalf("工具结果类型不符: %T", viewOutput.Result)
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
		t.Fatalf("序列化 TOOL_CALL_RESULT 节目卡失败: %v", err)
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

	if value.Relaxation == nil || len(value.Relaxation.Steps) != 1 || value.Relaxation.Steps[0].Dim != "genre_preference" ||
		value.Relaxation.Steps[0].Before != 2 || value.Relaxation.Steps[0].After != 2 {
		t.Fatalf("供给调节事实应只记录类型偏好一步: %+v", value.Relaxation)
	}
	if value.Relaxation.Threshold != 3 || value.Relaxation.Outcome != search.RelaxOutcomeExhausted {
		t.Fatalf("翻倍与供给调节后仍不足 3 条应为 exhausted: %+v", value.Relaxation)
	}

	// 终答非空且主检索经历初始、翻倍与一次扩大
	if result.FinalText == "" || !strings.Contains(result.FinalText, programSearchAnswer) {
		t.Fatalf("终答应为第二轮文本 %q，实际 %q", programSearchAnswer, result.FinalText)
	}
	if got := query.calls(); got != 3 {
		t.Fatalf("检索应为初始、翻倍与供给调节共 3 次，实际 %d 次", got)
	}
}

// TestProgramSearchNeighborCityRelaxation 验证本城无结果时扩大到配置的热门城市，生效城市仍为本城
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
	resultIdx := emitter.indexOf("TOOL_CALL_RESULT")
	if resultIdx < 0 {
		t.Fatalf("缺少 TOOL_CALL_RESULT 帧: %v", emitter.names())
	}
	toolResult, ok := events[resultIdx].(*vo.ToolCallResult)
	if !ok {
		t.Fatalf("结果帧必须为 TOOL_CALL_RESULT，实际: %+v", events[resultIdx])
	}
	var value vo.SearchProgramsResult
	if err := json.Unmarshal([]byte(toolResult.Content), &value); err != nil {
		t.Fatalf("TOOL_CALL_RESULT.content 应为结果 JSON: %v", err)
	}
	if len(value.ProgramCards) != 1 || value.ProgramCards[0].City != "苏州" {
		t.Fatalf("应返回热门城市节目，实际 %+v", value.ProgramCards)
	}
	if value.Relaxation == nil || len(value.Relaxation.Steps) != 2 ||
		value.Relaxation.Steps[0].Dim != "genre_preference" || value.Relaxation.Steps[1].Dim != "hot_cities" {
		t.Fatalf("供给调节步骤应依次为类型偏好与热门城市，实际 %+v", value.Relaxation)
	}
	if !slices.Equal(value.Relaxation.Steps[1].Cities, []string{"上海", "苏州"}) {
		t.Fatalf("热门城市步骤应记录原城市在前的城市集合，实际 %+v", value.Relaxation.Steps[1])
	}
	if value.Relaxation.Outcome != search.RelaxOutcomeExhausted {
		t.Fatalf("扩大后仍不足阈值应为 exhausted，实际 %q", value.Relaxation.Outcome)
	}
	if value.WorkingMemory == nil || !slices.Equal(value.WorkingMemory.Spec.City, []string{"上海"}) {
		t.Fatalf("生效城市应保持本城上海，实际 %+v", value.WorkingMemory)
	}
	if len(query.queriesFor("苏州")) == 0 {
		t.Fatalf("应对热门城市苏州发起检索，实际检索城市: %+v", query.queries)
	}
}

// programSearchThresholdQuery 阈值扩大用例替身：带类型标签时只有 2 条，去掉类型标签后有 3 条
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

// TestProgramSearchThresholdRelaxStops 验证扩大后达到阈值即停，帧序与 TOOL_CALL_RESULT 的供给调节事实一致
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

	// 帧序：TOOL_CALL_START → ARGS → END → TOOL_CALL_RESULT，且结果帧早于文本增量
	names := emitter.names()
	startIdx := emitter.indexOf("TOOL_CALL_START")
	argsIdx := emitter.indexOf("TOOL_CALL_ARGS")
	endIdx := emitter.indexOf("TOOL_CALL_END")
	resultIdx := emitter.indexOf("TOOL_CALL_RESULT")
	if startIdx < 0 || argsIdx != startIdx+1 || endIdx != argsIdx+1 || resultIdx != endIdx+1 {
		t.Fatalf("期望 TOOL_CALL_START → TOOL_CALL_ARGS → TOOL_CALL_END → TOOL_CALL_RESULT，实际: %v", names)
	}
	if emitter.countOf("TOOL_CALL_START") != 1 || emitter.countOf("TOOL_CALL_RESULT") != 1 {
		t.Fatalf("工具帧必须成对且唯一，实际: %v", names)
	}
	lastTextIdx := -1
	for i, name := range names {
		if name == "TEXT_MESSAGE_CONTENT" {
			lastTextIdx = i
		}
	}
	if lastTextIdx < 0 || lastTextIdx < resultIdx {
		t.Fatalf("最终文本增量必须晚于 TOOL_CALL_RESULT，实际: %v", names)
	}

	events := emitter.events()
	toolResult, ok := events[resultIdx].(*vo.ToolCallResult)
	if !ok {
		t.Fatalf("结果帧必须为 TOOL_CALL_RESULT，实际: %+v", events[resultIdx])
	}
	var value vo.SearchProgramsResult
	if err := json.Unmarshal([]byte(toolResult.Content), &value); err != nil {
		t.Fatalf("TOOL_CALL_RESULT.content 应为结果 JSON: %v", err)
	}
	if len(value.ProgramCards) != 3 {
		t.Fatalf("扩大后达到阈值应返回 3 张节目卡，实际 %d 张", len(value.ProgramCards))
	}
	relaxation := value.Relaxation
	if relaxation == nil || relaxation.Threshold != 3 || relaxation.Outcome != search.RelaxOutcomeMet {
		t.Fatalf("供给调节事实应为达到阈值: %+v", relaxation)
	}
	if len(relaxation.Steps) != 1 || relaxation.Steps[0].Dim != "genre_preference" ||
		relaxation.Steps[0].Before != 2 || relaxation.Steps[0].After != 3 {
		t.Fatalf("应只记录使结果达到阈值的类型供给调节步骤: %+v", relaxation.Steps)
	}
	if got := query.calls(); got != 3 {
		t.Fatalf("检索应为初始、翻倍与一次扩大共 3 次，实际 %d 次", got)
	}
}

// TestProgramSearchFullRoundFrames 验证一整轮生命周期帧序：RUN_STARTED → 工具帧 → TOOL_CALL_RESULT → 终答 → 唯一收口帧
func TestProgramSearchFullRoundFrames(t *testing.T) {
	fixture := newProgramSearchLogicFixture(t)
	const question = "想在上海看话剧，2 张"

	if err := fixture.logic.Run(context.Background(), fixture.frames, programSearchUserId, question); err != nil {
		t.Fatalf("单轮执行失败: %v", err)
	}

	names := fixture.frames.names()
	t.Logf("实际帧序: %v", names)
	if len(names) < 9 {
		t.Fatalf("帧数不足: %v", names)
	}
	if names[0] != "RUN_STARTED" {
		t.Fatalf("首帧必须为 RUN_STARTED，实际: %v", names)
	}

	// 工具帧：首帧之后完整出现 START → ARGS → END，结果帧紧随 END
	startIdx := fixture.frames.indexOf("TOOL_CALL_START")
	argsIdx := fixture.frames.indexOf("TOOL_CALL_ARGS")
	endIdx := fixture.frames.indexOf("TOOL_CALL_END")
	resultIdx := fixture.frames.indexOf("TOOL_CALL_RESULT")
	if startIdx < 1 || argsIdx != startIdx+1 || endIdx != argsIdx+1 || resultIdx != endIdx+1 {
		t.Fatalf("期望 RUN_STARTED 之后 TOOL_CALL_START → TOOL_CALL_ARGS → TOOL_CALL_END → TOOL_CALL_RESULT，实际: %v", names)
	}
	if fixture.frames.countOf("TOOL_CALL_START") != 1 || fixture.frames.countOf("TOOL_CALL_ARGS") != 1 ||
		fixture.frames.countOf("TOOL_CALL_END") != 1 || fixture.frames.countOf("TOOL_CALL_RESULT") != 1 ||
		fixture.frames.countOf("CUSTOM") != 0 {
		t.Fatalf("工具帧必须成对且唯一且无 CUSTOM 工具事件，实际: %v", names)
	}

	// 文本帧整体晚于结果帧且紧随其后
	textStartIdx := fixture.frames.indexOf("TEXT_MESSAGE_START")
	textEndIdx := fixture.frames.indexOf("TEXT_MESSAGE_END")
	if textStartIdx != resultIdx+1 || textEndIdx <= textStartIdx {
		t.Fatalf("文本帧必须紧随 TOOL_CALL_RESULT 且整体晚于结果帧，实际: %v", names)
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

	events := fixture.frames.events()
	toolStart, ok := events[startIdx].(*vo.ToolCallStart)
	if !ok || toolStart.ToolCallName != programSearchToolName || toolStart.ToolCallId == "" {
		t.Fatalf("工具调用开始帧字段不符: %+v", events[startIdx])
	}
	toolResult, ok := events[resultIdx].(*vo.ToolCallResult)
	if !ok || toolResult.ToolCallId != toolStart.ToolCallId {
		t.Fatalf("结果帧必须为 TOOL_CALL_RESULT 且与开始帧同 toolCallId: %+v", events[resultIdx])
	}
	var value vo.SearchProgramsResult
	if err := json.Unmarshal([]byte(toolResult.Content), &value); err != nil {
		t.Fatalf("TOOL_CALL_RESULT.content 应为结果 JSON: %v", err)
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
		t.Fatalf("翻倍与供给调节后仍不足阈值时应记录类型偏好步骤: %+v", value.Relaxation)
	}
	if value.Relaxation.Threshold != 3 || value.Relaxation.Outcome != search.RelaxOutcomeExhausted {
		t.Fatalf("阈值与结果状态不符: %+v", value.Relaxation)
	}
	if got := fixture.query.calls(); got != 3 {
		t.Fatalf("检索应为初始、翻倍与供给调节共 3 次，实际 %d 次", got)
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
	saved := fixture.workingMemory.snapshot(run.ConversationId)
	if saved == nil || !slices.Equal(saved.Spec.City, []string{"上海"}) {
		t.Fatalf("成功收口应提交本轮工作记忆: %+v", saved)
	}
	if !slices.Equal(saved.SearchedProgramIds, []int64{1001, 1002}) {
		t.Fatalf("工作记忆应记录本轮检索节目 ID: %+v", saved.SearchedProgramIds)
	}
}

// programSearchFixedQuery 固定命中集合的检索端口替身
type programSearchFixedQuery struct {
	mu   sync.Mutex
	ids  []int64
	seen int
}

var _ adapter.ProgramQueryClient = (*programSearchFixedQuery)(nil)

func (f *programSearchFixedQuery) SearchPrograms(_ context.Context, _ *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	f.mu.Lock()
	f.seen++
	f.mu.Unlock()
	hits := make([]*vo.ProgramHit, 0, len(f.ids))
	for _, id := range f.ids {
		hits = append(hits, programSearchHit(id))
	}
	return hits, nil
}

func (f *programSearchFixedQuery) ListProgramAttributes(_ context.Context, _ []int64) (map[int64]*vo.ProgramHit, error) {
	return nil, nil
}

func (f *programSearchFixedQuery) GetProgramDetail(_ context.Context, _ int64) (*vo.ProgramHit, error) {
	return nil, nil
}

// programSearchCustomCards 按序提取 CUSTOM program.card 的 programId
func programSearchCustomCards(t *testing.T, events []vo.Event) []string {
	t.Helper()
	ids := make([]string, 0)
	for _, event := range events {
		card, ok := event.(*vo.CustomProgramCard)
		if !ok {
			continue
		}
		if card.EventName != vo.ProgramCardEventName || card.Value == nil {
			t.Fatalf("program.card 帧字段不符: %+v", card)
		}
		ids = append(ids, card.Value.ProgramId)
	}
	return ids
}

// programSearchTextDeltas 拼接文本增量并校验同轮 messageId 固定
func programSearchTextDeltas(t *testing.T, events []vo.Event) string {
	t.Helper()
	var text strings.Builder
	messageId := ""
	for _, event := range events {
		content, ok := event.(*vo.TextMessageContent)
		if !ok {
			continue
		}
		if content.MessageId == "" || (messageId != "" && content.MessageId != messageId) {
			t.Fatalf("文本增量 messageId 必须同轮固定: %+v", content)
		}
		messageId = content.MessageId
		text.WriteString(content.Delta)
	}
	return text.String()
}

// TestProgramSearchProgramCardNoSemanticValidation 验证服务端不校验 program.card 语义：
// 本轮检索结果之外的 programId、重复 programId 均按语法层原样下发，正文剔除标记
func TestProgramSearchProgramCardNoSemanticValidation(t *testing.T) {
	answer := "推荐如下。\n[[card:1001]]\n[[card:1001]]\n[[card:9999]]\n[[card:1002]]"
	query := &programSearchFakeQuery{}
	runner := newProgramSearchRunnerWithModel(t, &programSearchModel{answer: answer}, query, nil)
	fixture := newProgramSearchLogicFixtureWithRunner(t, runner)

	if err := fixture.logic.Run(context.Background(), fixture.frames, programSearchUserId, "想在上海看话剧"); err != nil {
		t.Fatalf("单轮执行失败: %v", err)
	}

	const wantText = "推荐如下。\n\n\n\n"
	events := fixture.frames.events()
	ids := programSearchCustomCards(t, events)
	wantIds := []string{"1001", "1001", "9999", "1002"}
	if !slices.Equal(ids, wantIds) {
		t.Fatalf("服务端不应过滤非本轮检索或重复 programId: got %v want %v", ids, wantIds)
	}
	if fixture.frames.countOf("CUSTOM") != len(wantIds) {
		t.Fatalf("program.card 帧数不符: %v", fixture.frames.names())
	}
	if got := programSearchTextDeltas(t, events); got != wantText {
		t.Fatalf("文本增量应剔除节目标记: got %q want %q", got, wantText)
	}
	if fixture.frames.countOf("TEXT_MESSAGE_START") != 1 || fixture.frames.countOf("TEXT_MESSAGE_END") != 1 {
		t.Fatalf("文本帧必须唯一: %v", fixture.frames.names())
	}
	if fixture.frames.names()[len(events)-1] != "RUN_FINISHED" ||
		fixture.frames.countOf("RUN_FINISHED")+fixture.frames.countOf("RUN_ERROR") != 1 {
		t.Fatalf("收口帧必须唯一且为最后一帧: %v", fixture.frames.names())
	}

	run := fixture.runs.last()
	if run == nil || run.Status != enum.RunStatusFinished {
		t.Fatalf("轮次终态期望 finished: %+v", run)
	}
	if run.FinalText == nil || *run.FinalText != wantText {
		t.Fatalf("落库终答应干净无标记: got %v want %q", run.FinalText, wantText)
	}
	list := fixture.turns.snapshot(run.ConversationId)
	if len(list) != 1 || list[0].Answer != wantText {
		t.Fatalf("会话回答应干净无标记: %+v", list)
	}
}

// TestProgramSearchProgramCardOverLimit 验证服务端不限制 program.card 数量：超过 5 个标记仍全部原样下发
func TestProgramSearchProgramCardOverLimit(t *testing.T) {
	ids := []int64{3001, 3002, 3003, 3004, 3005, 3006}
	query := &programSearchFixedQuery{ids: ids}
	markers := make([]string, 0, len(ids)+1)
	wantIds := make([]string, 0, len(ids)+1)
	for _, id := range ids {
		markers = append(markers, fmt.Sprintf("[[card:%d]]", id))
		wantIds = append(wantIds, strconv.FormatInt(id, 10))
	}
	markers = append(markers, "[[card:9999]]")
	wantIds = append(wantIds, "9999")
	answer := "候选如下。\n" + strings.Join(markers, "\n")

	runner := newProgramSearchRunnerWithModel(t, &programSearchModel{answer: answer}, query, nil)
	fixture := newProgramSearchLogicFixtureWithRunner(t, runner)

	if err := fixture.logic.Run(context.Background(), fixture.frames, programSearchUserId, "想在上海看话剧"); err != nil {
		t.Fatalf("单轮执行失败: %v", err)
	}

	events := fixture.frames.events()
	gotIds := programSearchCustomCards(t, events)
	if !slices.Equal(gotIds, wantIds) {
		t.Fatalf("服务端不应限制 program.card 数量或过滤检索外节目: got %v want %v", gotIds, wantIds)
	}
	if fixture.frames.countOf("CUSTOM") != len(wantIds) {
		t.Fatalf("program.card 帧数不符: %v", fixture.frames.names())
	}
	wantText := "候选如下。\n" + strings.Repeat("\n", len(markers)-1)
	if got := programSearchTextDeltas(t, events); got != wantText {
		t.Fatalf("文本增量应剔除全部节目标记: got %q want %q", got, wantText)
	}
	run := fixture.runs.last()
	if run == nil || run.FinalText == nil || *run.FinalText != wantText {
		t.Fatalf("落库终答应干净无标记: %+v", run)
	}
	if list := fixture.turns.snapshot(run.ConversationId); len(list) != 1 || list[0].Answer != wantText {
		t.Fatalf("会话回答应干净无标记: %+v", list)
	}
}

// programSearchChainQuery 检索命中固定、详情返回指定节目的端口替身
type programSearchChainQuery struct {
	*programSearchFakeQuery
}

var _ adapter.ProgramQueryClient = (*programSearchChainQuery)(nil)

func (q *programSearchChainQuery) GetProgramDetail(_ context.Context, programId int64) (*vo.ProgramHit, error) {
	if programId != 1001 {
		return nil, nil
	}
	return programSearchHit(programId), nil
}

// programSearchChainModel 假模型：依次发起检索、详情与记忆写入工具调用，最后产出终答
type programSearchChainModel struct {
	mu   sync.Mutex
	step int
}

var _ model.BaseModel[*schema.Message] = (*programSearchChainModel)(nil)

func (m *programSearchChainModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return nil, errors.New("program search: 仅使用流式")
}

func (m *programSearchChainModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	m.step++
	step := m.step
	m.mu.Unlock()

	stream, writer := schema.Pipe[*schema.Message](4)
	go func() {
		defer writer.Close()
		switch step {
		case 1:
			sendProgramSearchToolCall(writer, "call_chain_search", programSearchToolName, programSearchArgs)
		case 2:
			sendProgramSearchToolCall(writer, "call_chain_detail", "get_program_detail", `{"programId":1001}`)
		case 3:
			sendProgramSearchToolCall(writer, "call_chain_remember", "remember_preference",
				`{"items":[{"slot":"genre_prefer","value":"话剧"}]}`)
		default:
			writer.Send(schema.AssistantMessage("已查询详情并记住偏好", nil), nil)
		}
	}()
	return stream, nil
}

// sendProgramSearchToolCall 发送单个工具调用消息
func sendProgramSearchToolCall(writer *schema.StreamWriter[*schema.Message], id, name, arguments string) {
	index := 0
	writer.Send(&schema.Message{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{{
			Index:    &index,
			ID:       id,
			Type:     "function",
			Function: schema.FunctionCall{Name: name, Arguments: arguments},
		}},
	}, nil)
}

// newProgramSearchChainRunner 装配检索、详情与记忆写入三个真实工具
func newProgramSearchChainRunner(t *testing.T, query adapter.ProgramQueryClient, writer memory.PreferenceWriter) *agent.EinoRunner {
	t.Helper()
	searchBridged, err := agent.NewBridgeTool[tools.SearchProgramsInput, tools.SearchProgramsModelView](newProgramSearchTool(query, nil))
	if err != nil {
		t.Fatalf("构造检索桥接工具失败: %v", err)
	}
	detailBridged, err := agent.NewBridgeTool[tools.ProgramDetailInput, tools.ProgramDetailModelView](tools.NewGetProgramDetailTool(query))
	if err != nil {
		t.Fatalf("构造详情桥接工具失败: %v", err)
	}
	rememberBridged, err := agent.NewBridgeTool[tools.RememberPreferenceInput, tools.RememberPreferenceModelView](
		tools.NewRememberPreferenceTool(writer))
	if err != nil {
		t.Fatalf("构造记忆桥接工具失败: %v", err)
	}
	runner, err := agent.NewEinoRunner(&agent.EinoRunnerConfig{
		Model:       &programSearchChainModel{},
		Instruction: "系统提示",
		MaxStep:     8,
		NewId:       func() string { return "msg_program_chain" },
		Tools:       []tool.BaseTool{searchBridged, detailBridged, rememberBridged},
	})
	if err != nil {
		t.Fatalf("构造运行器失败: %v", err)
	}
	return runner
}

// TestProgramSearchDetailAndMemoryToolChain 验证检索、详情与记忆工具链路：工具结果帧完整、不下发状态快照、记忆落库
func TestProgramSearchDetailAndMemoryToolChain(t *testing.T) {
	repo := &memoryE2EPreferenceRepo{}
	normalizer := &memoryE2ENormalizer{candidates: map[string][]string{"话剧": {"话剧"}}}
	manager := memory.NewManager(repo, normalizer, nil)
	query := &programSearchChainQuery{programSearchFakeQuery: &programSearchFakeQuery{}}
	fixture := newProgramSearchLogicFixtureWithRunner(t, newProgramSearchChainRunner(t, query, manager))

	if err := fixture.logic.Run(context.Background(), fixture.frames, programSearchUserId, "想在上海看话剧，2 张"); err != nil {
		t.Fatalf("单轮执行失败: %v", err)
	}

	names := fixture.frames.names()
	if fixture.frames.countOf("TOOL_CALL_START") != 3 || fixture.frames.countOf("TOOL_CALL_END") != 3 ||
		fixture.frames.countOf("TOOL_CALL_RESULT") != 3 {
		t.Fatalf("应完成检索、详情与记忆三次工具调用: %v", names)
	}

	events := fixture.frames.events()
	results := make([]*vo.ToolCallResult, 0, 3)
	resultIndexes := make([]int, 0, 3)
	for i, event := range events {
		if result, ok := event.(*vo.ToolCallResult); ok {
			results = append(results, result)
			resultIndexes = append(resultIndexes, i)
		}
	}
	if len(results) != 3 {
		t.Fatalf("TOOL_CALL_RESULT 帧数不符: %d", len(results))
	}
	if results[0].ToolCallId != "call_chain_search" || results[1].ToolCallId != "call_chain_detail" ||
		results[2].ToolCallId != "call_chain_remember" {
		t.Fatalf("工具结果 toolCallId 顺序不符: %+v", results)
	}
	var searchValue vo.SearchProgramsResult
	if err := json.Unmarshal([]byte(results[0].Content), &searchValue); err != nil || searchValue.Tool != programSearchToolName {
		t.Fatalf("检索结果不符: err=%v value=%+v", err, searchValue)
	}
	var detailValue vo.ProgramDetailResult
	if err := json.Unmarshal([]byte(results[1].Content), &detailValue); err != nil || detailValue.Tool != "get_program_detail" {
		t.Fatalf("详情结果不符: err=%v value=%+v", err, detailValue)
	}
	var rememberValue vo.RememberPreferenceResult
	if err := json.Unmarshal([]byte(results[2].Content), &rememberValue); err != nil ||
		rememberValue.Tool != "remember_preference" || len(rememberValue.Items) != 1 ||
		!rememberValue.Items[0].Written || rememberValue.Items[0].Value != "话剧" {
		t.Fatalf("记忆写入结果不符: err=%v value=%+v", err, rememberValue)
	}

	if textStartIdx := fixture.frames.indexOf("TEXT_MESSAGE_START"); textStartIdx <= resultIndexes[2] {
		t.Fatalf("三次工具结果帧必须均早于文本消息: %v", names)
	}
	if got := fixture.frames.countOf("RUN_FINISHED") + fixture.frames.countOf("RUN_ERROR"); got != 1 ||
		names[len(names)-1] != "RUN_FINISHED" {
		t.Fatalf("收口帧必须唯一且为最后一帧: %v", names)
	}

	if !repo.contains(programSearchUserId, enum.SlotGenrePrefer, "话剧") {
		t.Fatal("remember_preference 工具应把归一后的偏好落库")
	}
	run := fixture.runs.last()
	if run == nil || run.Status != enum.RunStatusFinished || run.FinalText == nil ||
		*run.FinalText != "已查询详情并记住偏好" {
		t.Fatalf("轮次终态或终答不符: %+v", run)
	}
	if list := fixture.turns.snapshot(run.ConversationId); len(list) != 1 || list[0].Answer != "已查询详情并记住偏好" {
		t.Fatalf("问答对与终答不一致: %+v", list)
	}
}
