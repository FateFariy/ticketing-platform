package integration

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	assistantlogic "github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/memory"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/logic/tools/search"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	memoryE2EUserId         int64 = 92001             // 用例用户标识
	memoryE2EConversationId       = "conv-memory-e2e" // 用例会话标识
	memoryE2EGenreMystery         = "悬疑"              // 用例正向偏好取值一
	memoryE2EGenreDrama           = "话剧"              // 用例正向偏好取值二
	memoryE2EGenreHorror          = "恐怖"              // 用例负向偏好取值
	memoryE2ERecallHeader         = "以下为用户历史偏好，与本轮冲突以本轮为准"
)

// memoryE2ENow 用例固定时钟
var memoryE2ENow = time.Date(2026, 7, 1, 10, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))

// memoryE2EPreferenceRepo 偏好仓储替身，按唯一键维护内存记录
type memoryE2EPreferenceRepo struct {
	mu   sync.Mutex
	data []*entity.UserPreference
}

var _ adapter.UserPreferenceRepository = (*memoryE2EPreferenceRepo)(nil)

func (r *memoryE2EPreferenceRepo) ListUserPreferenceByUser(_ context.Context, userId int64, limit int) ([]*entity.UserPreference, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 {
		return []*entity.UserPreference{}, nil
	}
	out := make([]*entity.UserPreference, 0, len(r.data))
	for i := len(r.data) - 1; i >= 0 && len(out) < limit; i-- {
		if r.data[i].UserId == userId {
			out = append(out, r.data[i])
		}
	}
	return out, nil
}

func (r *memoryE2EPreferenceRepo) UpsertUserPreferences(_ context.Context, facts []*entity.UserPreference) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, fact := range facts {
		if at := slices.IndexFunc(r.data, func(existing *entity.UserPreference) bool {
			return existing.UserId == fact.UserId && existing.Slot == fact.Slot && existing.Value == fact.Value
		}); at >= 0 {
			clone := *fact
			r.data[at] = &clone
			continue
		}
		clone := *fact
		r.data = append(r.data, &clone)
	}
	return nil
}

func (r *memoryE2EPreferenceRepo) DeleteUserPreferenceBySlot(_ context.Context, userId int64, slot enum.Slot, value string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := make([]*entity.UserPreference, 0, len(r.data))
	var deleted int64
	for _, existing := range r.data {
		if existing.UserId == userId && existing.Slot == slot && (value == "" || existing.Value == value) {
			deleted++
			continue
		}
		kept = append(kept, existing)
	}
	r.data = kept
	return deleted, nil
}

func (r *memoryE2EPreferenceRepo) DeleteUserPreferenceByIds(_ context.Context, userId int64, preferenceId ...string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := make([]*entity.UserPreference, 0, len(r.data))
	var deleted int64
	for _, existing := range r.data {
		match := existing.UserId == userId && (len(preferenceId) == 0 || slices.Contains(preferenceId, existing.PreferenceId))
		if match {
			deleted++
			continue
		}
		kept = append(kept, existing)
	}
	r.data = kept
	return deleted, nil
}

// count 返回指定用户当前存量偏好条数
func (r *memoryE2EPreferenceRepo) count(userId int64) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	var count int
	for _, existing := range r.data {
		if existing.UserId == userId {
			count++
		}
	}
	return count
}

// memoryE2ENormalizeRequest 单次批量归一入参
type memoryE2ENormalizeRequest struct {
	kind   enum.TagKind // 标签维度
	values []string     // 请求取值
}

// memoryE2ENormalizer 标签归一端口替身：按取值回填预设候选，未配置的取值按无候选处理
type memoryE2ENormalizer struct {
	mu         sync.Mutex
	calls      int                         // 被归一的不同取值次数（按批内取值累加）
	requests   []memoryE2ENormalizeRequest // 每次批量归一入参
	candidates map[string][]string         // 取值 → 候选
	failing    map[string]bool             // 取值 → 归一不可用
}

var _ adapter.TagNormalizer = (*memoryE2ENormalizer)(nil)

// NormalizeTags 记录每组入参并按取值逐项回填候选；失败取值只让该组结果带 Err
func (n *memoryE2ENormalizer) NormalizeTags(_ context.Context,
	items []*vo.TagNormalizeItem) ([]*vo.TagNormalizeItemResult, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	results := make([]*vo.TagNormalizeItemResult, 0, len(items))
	for _, item := range items {
		n.calls += len(item.Values)
		n.requests = append(n.requests, memoryE2ENormalizeRequest{
			kind:   item.Kind,
			values: append([]string(nil), item.Values...),
		})
		result := &vo.TagNormalizeItemResult{Kind: item.Kind}
		for _, value := range item.Values {
			if n.failing[value] {
				result.Err = "program unavailable"
				break
			}
			result.Candidates = append(result.Candidates, n.candidates[value])
		}
		results = append(results, result)
	}
	return results, nil
}

// callCount 返回累计被归一的取值次数
func (n *memoryE2ENormalizer) callCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.calls
}

// requestsSnapshot 返回批量归一入参快照
func (n *memoryE2ENormalizer) requestsSnapshot() []memoryE2ENormalizeRequest {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]memoryE2ENormalizeRequest(nil), n.requests...)
}

// memoryE2EProbe 检索端口替身：按 include 标签回填命中的类型节目
type memoryE2EProbe struct {
	mu      sync.Mutex
	queries []*vo.ProgramQuery
}

var _ adapter.ProgramQueryClient = (*memoryE2EProbe)(nil)

func (p *memoryE2EProbe) SearchPrograms(_ context.Context, q *vo.ProgramQuery) ([]*vo.ProgramHit, error) {
	p.mu.Lock()
	clone := *q
	p.queries = append(p.queries, &clone)
	p.mu.Unlock()

	genre := memoryE2EGenreDrama
	for _, tag := range q.IncludeTags {
		if tag.Kind == enum.TagKindGenre {
			genre = tag.Value
			break
		}
	}
	return []*vo.ProgramHit{memoryE2EHit(genre)}, nil
}

func (p *memoryE2EProbe) ListProgramAttributes(_ context.Context, _ []int64) (map[int64]*vo.ProgramHit, error) {
	return nil, nil
}

func (p *memoryE2EProbe) GetProgramDetail(_ context.Context, _ int64) (*vo.ProgramHit, error) {
	return nil, nil
}

// markQueries 返回当前累计检索次数，供后续断言只观察新增下推
func (p *memoryE2EProbe) markQueries() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.queries)
}

// pushedGenreSince 判断 mark 之后是否下推过指定取值的类型 include 标签
func (p *memoryE2EProbe) pushedGenreSince(mark int, value string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, q := range p.queries[mark:] {
		for _, tag := range q.IncludeTags {
			if tag.Kind == enum.TagKindGenre && tag.Value == value {
				return true
			}
		}
	}
	return false
}

// memoryE2EHit 构造可售节目
func memoryE2EHit(genre string) *vo.ProgramHit {
	price := common.RequireFromString("180.00")
	return &vo.ProgramHit{
		ProgramId:     1,
		Name:          "演出",
		City:          "上海",
		Venue:         "上海大剧院",
		Genres:        []string{genre},
		Listed:        true,
		MinPrice:      &price,
		SaleStartTime: memoryE2ENow.Add(-24 * time.Hour),
		Categories: []*vo.CategoryItem{{
			CategoryId: 11, Name: "A档", Price: &price, Total: 20, Remain: 5, ShowTimeId: 100,
		}},
		ShowTimes: []*vo.ShowTimeBrief{{
			ShowTimeId: 100,
			ShowTime:   memoryE2ENow.Add(24 * time.Hour),
		}},
	}
}

// memoryE2EWorkingMemory 工作记忆缓存替身
type memoryE2EWorkingMemory struct {
	mu    sync.Mutex
	data  map[string]*vo.WorkingMemory
	loads int
	saves int
}

var _ adapter.WorkingMemoryStore = (*memoryE2EWorkingMemory)(nil)

func (s *memoryE2EWorkingMemory) Load(_ context.Context, conversationId string) (*vo.WorkingMemory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loads++
	return s.data[conversationId], nil
}

func (s *memoryE2EWorkingMemory) Save(_ context.Context, conversationId string, memory *vo.WorkingMemory) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saves++
	s.data[conversationId] = memory
	return nil
}

// counts 返回工作记忆加载与提交次数
func (s *memoryE2EWorkingMemory) counts() (int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loads, s.saves
}

// snapshot 返回指定会话已提交的工作记忆副本
func (s *memoryE2EWorkingMemory) snapshot(conversationId string) *vo.WorkingMemory {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data[conversationId]
}

// memoryE2ERunner 生成端口替身：记录运行入参并直接返回终答文本
type memoryE2ERunner struct {
	mu    sync.Mutex
	input *vo.RunInput
}

var _ adapter.AgentRunner = (*memoryE2ERunner)(nil)

func (r *memoryE2ERunner) AgentRun(_ context.Context, in *vo.RunInput, _ adapter.Emitter) (*vo.RunResult, error) {
	r.mu.Lock()
	clone := *in
	r.input = &clone
	r.mu.Unlock()
	return &vo.RunResult{FinalText: "已记录你的偏好", Steps: 1}, nil
}

// memoryBlock 返回最近一轮的注入块
func (r *memoryE2ERunner) memoryBlock() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.input == nil {
		return ""
	}
	return r.input.MemoryBlock
}

// memoryE2EWeights 与默认配置一致的排序权重
func memoryE2EWeights() *search.RankWeights {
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

// newMemoryE2ETool 组装真实检索工具，记忆端口指向真实管理器
func newMemoryE2ETool(probe adapter.ProgramQueryClient, reader memory.PreferenceReader) *tools.SearchProgramsTool {
	orchestrator := search.NewOrchestrator(
		probe,
		search.NewSignalLoader(nil, nil, 0),
		reader,
		nil,
		memoryE2EWeights(),
		func() time.Time { return memoryE2ENow },
		3,
		nil,
		20,
		50,
		3,
	)
	return tools.NewSearchProgramsTool(orchestrator)
}

// TestPreferenceMemoryEndToEnd 验证一次调用批量写入多槽位多值 → 下一轮注入与补空生效 →
// 一次调用批量遗忘多项 → 本轮不再补入 → 下一轮注入不含这些值
func TestPreferenceMemoryEndToEnd(t *testing.T) {
	repo := &memoryE2EPreferenceRepo{}
	probe := &memoryE2EProbe{}
	normalizer := &memoryE2ENormalizer{candidates: map[string][]string{
		memoryE2EGenreMystery: {memoryE2EGenreMystery},
		memoryE2EGenreDrama:   {memoryE2EGenreDrama},
	}}
	manager := memory.NewManager(repo, normalizer, nil)

	var counter int64
	runner := &memoryE2ERunner{}
	logic := assistantlogic.NewAssistantLogic(
		newLifecycleConversationRepo(),
		newLifecycleTurnRepo(),
		newLifecycleRunRepo(),
		runner,
		manager,
		repo,
		time.Minute,
		time.Minute,
		0,
		72*time.Hour,
		30*time.Minute,
		&memoryE2EWorkingMemory{data: make(map[string]*vo.WorkingMemory)},
		"owner-memory-e2e",
		func() time.Time { return memoryE2ENow },
		func() string { return fmt.Sprintf("mem-%d", atomic.AddInt64(&counter, 1)) },
	)
	ctx := adapter.WithConversationContext(context.Background(), &adapter.ConversationContext{
		ConversationId: memoryE2EConversationId,
		UserId:         memoryE2EUserId,
	})

	// 模型一次调用 remember_preference 写入多槽位多值
	rememberTool := tools.NewRememberPreferenceTool(manager)
	remembered, err := rememberTool.Invoke(ctx, &tools.RememberPreferenceInput{Items: []*tools.RememberPreferenceItem{
		{Slot: string(enum.SlotGenrePrefer), Value: memoryE2EGenreMystery},
		{Slot: string(enum.SlotGenrePrefer), Value: memoryE2EGenreDrama},
		{Slot: string(enum.SlotGenreAvoid), Value: memoryE2EGenreHorror},
	}})
	if err != nil {
		t.Fatalf("模型调用 remember_preference 失败: %v", err)
	}
	rememberPayload := memoryE2ERememberPayload(t, remembered)
	if rememberPayload.Truncated || len(rememberPayload.Items) != 3 {
		t.Fatalf("批量写入应返回 3 项且未截断: %+v", rememberPayload)
	}
	for _, item := range rememberPayload.Items {
		if !item.Written || item.Reason != "" {
			t.Fatalf("批量写入应逐项成功: %+v", item)
		}
	}
	if got := repo.count(memoryE2EUserId); got != 3 {
		t.Fatalf("批量写入后应落库 3 条偏好，实际 %d", got)
	}
	if got := normalizer.callCount(); got != 3 {
		t.Fatalf("批量写入应归一 3 个取值，实际 %d", got)
	}

	// 下一轮注入块应同时含三个取值与固定块首文案
	if err := logic.Run(context.Background(), &programSearchEmitter{}, memoryE2EUserId, "我平时更喜欢悬疑和话剧，不看恐怖"); err != nil {
		t.Fatalf("写入后的轮次执行失败: %v", err)
	}
	block := runner.memoryBlock()
	if !strings.Contains(block, memoryE2ERecallHeader) {
		t.Fatalf("注入块应含固定块首文案，实际 %q", block)
	}
	for _, value := range []string{memoryE2EGenreMystery, memoryE2EGenreDrama, memoryE2EGenreHorror} {
		if !strings.Contains(block, value) {
			t.Fatalf("注入块应含已写入偏好 %q，实际 %q", value, block)
		}
	}

	// 记忆补空：正向槽位投影为 include 并下推，负向槽位投影为 exclude
	mark := probe.markQueries()
	tool := newMemoryE2ETool(probe, manager)
	out, err := tool.Invoke(ctx, &tools.SearchProgramsInput{})
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}
	tags := memoryE2ESearchPayload(t, out).WorkingMemory.Spec.Tags
	projected := manager.Tags(ctx, memoryE2EUserId)
	for _, value := range []string{memoryE2EGenreMystery, memoryE2EGenreDrama} {
		if !memoryE2EHasInclude(projected, enum.TagKindGenre, value) {
			t.Fatalf("正向类型偏好 %q 应投影为 include 标签: %+v", value, projected)
		}
	}
	// 检索补空对同一维度只取一个 include 标签，仓储倒序返回故实际补入「话剧」
	if !memoryE2EHasInclude(tags, enum.TagKindGenre, memoryE2EGenreDrama) {
		t.Fatalf("记忆补空应把正向类型偏好写入生效规格: %+v", tags)
	}
	if !probe.pushedGenreSince(mark, memoryE2EGenreDrama) {
		t.Fatal("记忆补空应下推到检索")
	}
	if !memoryE2EHasMemoryExclude(tags, enum.TagKindGenre, memoryE2EGenreHorror) {
		t.Fatalf("负向类型偏好应投影为记忆来源的 exclude 标签: %+v", tags)
	}

	// 模型一次调用 forget_preference 删除多项
	forgetTool := tools.NewForgetPreferenceTool(manager)
	forgot, err := forgetTool.Invoke(ctx, &tools.ForgetPreferenceInput{Items: []*tools.ForgetPreferenceItem{
		{Slot: string(enum.SlotGenrePrefer), Value: memoryE2EGenreMystery},
		{Slot: string(enum.SlotGenrePrefer), Value: memoryE2EGenreDrama},
		{Slot: string(enum.SlotGenreAvoid), Value: memoryE2EGenreHorror},
	}})
	if err != nil {
		t.Fatalf("遗忘偏好失败: %v", err)
	}
	forgetPayload := memoryE2EForgetPayload(t, forgot)
	if forgetPayload.Truncated || len(forgetPayload.Items) != 3 {
		t.Fatalf("批量遗忘应返回 3 项且未截断: %+v", forgetPayload)
	}
	for _, item := range forgetPayload.Items {
		if item.Reason != "" || item.Deleted != 1 {
			t.Fatalf("批量遗忘应逐项删除 1 条: %+v", item)
		}
	}
	if got := repo.count(memoryE2EUserId); got != 0 {
		t.Fatalf("批量遗忘后存量偏好应为空，实际 %d", got)
	}

	// 遗忘后本轮检索不再补入，下推也不再包含这些取值
	mark = probe.markQueries()
	afterForget := newMemoryE2ETool(probe, manager)
	afterOut, err := afterForget.Invoke(ctx, &tools.SearchProgramsInput{})
	if err != nil {
		t.Fatalf("遗忘后检索失败: %v", err)
	}
	afterTags := memoryE2ESearchPayload(t, afterOut).WorkingMemory.Spec.Tags
	for _, value := range []string{memoryE2EGenreMystery, memoryE2EGenreDrama} {
		if memoryE2EHasInclude(afterTags, enum.TagKindGenre, value) {
			t.Fatalf("遗忘后本轮不应再补入 %q: %+v", value, afterTags)
		}
		if probe.pushedGenreSince(mark, value) {
			t.Fatalf("遗忘后不应再下推 %q", value)
		}
	}
	if tags := manager.Tags(ctx, memoryE2EUserId); len(tags) != 0 {
		t.Fatalf("遗忘后不应再投影标签: %+v", tags)
	}

	// 下一轮注入块不含已遗忘的取值
	if err := logic.Run(context.Background(), &programSearchEmitter{}, memoryE2EUserId, "再看看有什么推荐"); err != nil {
		t.Fatalf("遗忘后的轮次执行失败: %v", err)
	}
	afterBlock := runner.memoryBlock()
	for _, value := range []string{memoryE2EGenreMystery, memoryE2EGenreDrama, memoryE2EGenreHorror} {
		if strings.Contains(afterBlock, value) {
			t.Fatalf("下一轮注入块不应含已遗忘的取值 %q: %q", value, afterBlock)
		}
	}
}

// memoryE2EHasInclude 判断标签列表是否含指定维度与取值的 include 标签
func memoryE2EHasInclude(tags []*vo.TagCondition, kind enum.TagKind, value string) bool {
	for _, tag := range tags {
		if tag.Kind == kind && tag.Value == value && tag.Polarity == enum.TagPolarityInclude {
			return true
		}
	}
	return false
}

// memoryE2EHasMemoryExclude 判断标签列表是否含指定维度与取值、来源为记忆的 exclude 标签
func memoryE2EHasMemoryExclude(tags []*vo.TagCondition, kind enum.TagKind, value string) bool {
	for _, tag := range tags {
		if tag.Kind == kind && tag.Value == value && tag.Polarity == enum.TagPolarityExclude && tag.Source == enum.TagSourceMemory {
			return true
		}
	}
	return false
}

// memoryE2ESearchPayload 断言检索工具结果载荷类型并返回具体载荷
func memoryE2ESearchPayload(t *testing.T, out *tools.ToolOutput) *vo.SearchProgramsResult {
	t.Helper()
	payload, ok := out.Result.(*vo.SearchProgramsResult)
	if !ok || payload == nil {
		t.Fatalf("检索工具结果载荷类型不符: %T", out.Result)
	}
	return payload
}

// memoryE2ERememberPayload 断言记忆写入工具结果载荷类型并返回具体载荷
func memoryE2ERememberPayload(t *testing.T, out *tools.ToolOutput) *vo.RememberPreferenceResult {
	t.Helper()
	payload, ok := out.Result.(*vo.RememberPreferenceResult)
	if !ok || payload == nil {
		t.Fatalf("记忆写入工具结果载荷类型不符: %T", out.Result)
	}
	return payload
}

// memoryE2EForgetPayload 断言遗忘工具结果载荷类型并返回具体载荷
func memoryE2EForgetPayload(t *testing.T, out *tools.ToolOutput) *vo.ForgetPreferenceResult {
	t.Helper()
	payload, ok := out.Result.(*vo.ForgetPreferenceResult)
	if !ok || payload == nil {
		t.Fatalf("遗忘工具结果载荷类型不符: %T", out.Result)
	}
	return payload
}
