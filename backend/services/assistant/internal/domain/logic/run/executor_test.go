package run

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
	errorx "github.com/swiftbit/ticketing-platform/services/assistant/internal/error"
)

// testRunState 构造供单方法测试直接驱动的轮次状态
func testRunState(cutoff ...time.Time) *runState {
	st := &runState{
		genCtx: context.Background(),
		conv:   &entity.Conversation{ConversationId: "conv-1", UserId: 1001},
	}
	if len(cutoff) > 0 {
		st.injectCutoff = cutoff[0]
	}
	return st
}

// TestTextCollectorCardsAndMarkers 覆盖节目卡快照覆盖与多字节文本 rune 偏移采集
func TestTextCollectorCardsAndMarkers(t *testing.T) {
	const firstCards = `{"tool":"search_programs","programCards":[{"programId":"101","title":"甲"},{"programId":"102","title":"乙"}]}`
	const secondCards = `{"tool":"search_programs","programCards":[{"programId":"202","title":"丙"}]}`
	const detailResult = `{"tool":"get_program_detail"}`

	tests := []struct {
		name       string
		events     []vo.Event
		wantIds    []string
		wantMarker []vo.CardMarker
	}{
		{
			name: "多字节文本按 rune 计数记录插入位置",
			events: []vo.Event{
				vo.NewTextMessageContent("m1", "上海"),
				vo.NewTextMessageContent("m1", "的话剧"),
				vo.NewToolCallResult("c1", firstCards),
				vo.NewCustomProgramCard("101"),
				vo.NewTextMessageContent("m1", "门票"),
				vo.NewCustomProgramCard("102"),
			},
			wantIds: []string{"101", "102"},
			wantMarker: []vo.CardMarker{
				{ProgramId: "101", Offset: 5},
				{ProgramId: "102", Offset: 7},
			},
		},
		{
			name: "同轮多次检索以最近一批节目卡覆盖",
			events: []vo.Event{
				vo.NewToolCallResult("c1", firstCards),
				vo.NewTextMessageContent("m1", "A"),
				vo.NewCustomProgramCard("101"),
				vo.NewToolCallResult("c2", secondCards),
				vo.NewTextMessageContent("m1", "B"),
				vo.NewCustomProgramCard("202"),
			},
			wantIds: []string{"202"},
			wantMarker: []vo.CardMarker{
				{ProgramId: "101", Offset: 1},
				{ProgramId: "202", Offset: 2},
			},
		},
		{
			name: "非检索工具结果不改动节目卡快照",
			events: []vo.Event{
				vo.NewToolCallResult("c1", firstCards),
				vo.NewToolCallResult("c2", detailResult),
			},
			wantIds:    []string{"101", "102"},
			wantMarker: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collector := &textCollector{sink: &frameRecorder{}}
			for _, ev := range tt.events {
				if err := collector.Emit(context.Background(), ev); err != nil {
					t.Fatalf("采集事件 %s 失败: %v", ev.Name(), err)
				}
			}
			gotIds := make([]string, 0, len(collector.Cards()))
			for _, card := range collector.Cards() {
				gotIds = append(gotIds, strconv.FormatInt(card.ProgramId, 10))
			}
			if !slices.Equal(gotIds, tt.wantIds) {
				t.Fatalf("节目卡快照不符: 期望 %v，实际 %v", tt.wantIds, gotIds)
			}
			gotMarkers := collector.Markers()
			if len(gotMarkers) != len(tt.wantMarker) {
				t.Fatalf("卡片段位置数量不符: 期望 %v，实际 %v", tt.wantMarker, gotMarkers)
			}
			for i, want := range tt.wantMarker {
				if *gotMarkers[i] != want {
					t.Fatalf("第 %d 个卡片段位置不符: 期望 %+v，实际 %+v", i, want, *gotMarkers[i])
				}
			}
		})
	}
}

// TestAssistantRunPersistsOnlyMarkedCards 成功收口按卡片段收敛落库节目卡；无标记时保留完整快照
func TestAssistantRunPersistsOnlyMarkedCards(t *testing.T) {
	const searchResult = `{"tool":"search_programs","programCards":[{"programId":"101","title":"甲"},{"programId":"102","title":"乙"}]}`
	tests := []struct {
		name    string
		events  []vo.Event
		wantIds []int64
	}{
		{
			name: "仅落库标记命中的节目卡",
			events: []vo.Event{
				vo.NewToolCallResult("call-1", searchResult),
				vo.NewCustomProgramCard("102"),
			},
			wantIds: []int64{102},
		},
		{
			name: "无标记时保留全部节目卡",
			events: []vo.Event{
				vo.NewToolCallResult("call-1", searchResult),
			},
			wantIds: []int64{101, 102},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture()
			f.runner.text = "上海的话剧"
			f.runner.events = tt.events
			f.runner.result = &vo.RunResult{Steps: 1}
			if err := f.newExecutor().Execute(context.Background(), f.emitter, 1001, "话剧"); err != nil {
				t.Fatalf("运行返回错误: %v", err)
			}
			turns := f.turns.snapshot()
			if len(turns) != 1 {
				t.Fatalf("期望一轮问答，实际 %d 轮", len(turns))
			}
			cards := turns[0].ProgramCards
			if len(cards) != len(tt.wantIds) {
				t.Fatalf("落库节目卡数量不符: got %d, want %d (%+v)", len(cards), len(tt.wantIds), cards)
			}
			for i, want := range tt.wantIds {
				if cards[i].ProgramId != want {
					t.Fatalf("第 %d 张节目卡不符: got %d, want %d", i, cards[i].ProgramId, want)
				}
			}
		})
	}
}

// TestAssistantRunPersistsCardsAndMarkers 成功收口随回答一并落库节目卡快照与插入位置
func TestAssistantRunPersistsCardsAndMarkers(t *testing.T) {
	f := newRunFixture()
	f.runner.text = "上海的话剧"
	f.runner.events = []vo.Event{
		vo.NewToolCallResult("call-1", `{"tool":"search_programs","programCards":[{"programId":"101","title":"甲"}]}`),
		vo.NewCustomProgramCard("101"),
	}
	f.runner.result = &vo.RunResult{Steps: 1}

	if err := f.newExecutor().Execute(context.Background(), f.emitter, 1001, "话剧"); err != nil {
		t.Fatalf("运行返回错误: %v", err)
	}
	turns := f.turns.snapshot()
	if len(turns) != 1 {
		t.Fatalf("期望一轮问答，实际 %d 轮", len(turns))
	}
	cards := turns[0].ProgramCards
	if len(cards) != 1 || cards[0].ProgramId != 101 || cards[0].Title != "甲" {
		t.Fatalf("节目卡快照不符: %+v", cards)
	}
	markers := turns[0].CardMarkers
	if len(markers) != 1 || *markers[0] != (vo.CardMarker{ProgramId: "101", Offset: 5}) {
		t.Fatalf("卡片段位置不符: %+v", markers)
	}
}

// TestAssistantRunPersistsTraceOnlyOnSuccess 仅成功收口随回答补写执行轨迹，取消与失败不写轨迹
func TestAssistantRunPersistsTraceOnlyOnSuccess(t *testing.T) {
	wantTrace := []*vo.ExecutionTraceItem{
		{Kind: vo.TraceKindReasoning, Text: "先想想"},
		{Kind: vo.TraceKindTool, ToolCallId: "call-a", ToolName: "search_programs", Args: `{"q":"x"}`, Result: `{"tool":"search_programs"}`, Status: vo.TraceStatusDone},
	}
	cases := []struct {
		name      string
		genErr    error
		wantTrace []*vo.ExecutionTraceItem
	}{
		{name: "成功收口写入完整轨迹", wantTrace: wantTrace},
		{name: "取消收口不写轨迹", genErr: context.Canceled},
		{name: "失败收口不写轨迹", genErr: errors.New("模型不可用")},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture()
			f.runner.text = "回答"
			f.runner.err = tt.genErr
			f.runner.result = &vo.RunResult{Steps: 1}
			f.runner.events = []vo.Event{
				vo.NewReasoningContent("先想想"),
				vo.NewToolCallStart("call-a", "search_programs"),
				vo.NewToolCallArgs("call-a", `{"q":"x"}`),
				vo.NewToolCallEnd("call-a"),
				vo.NewToolCallResult("call-a", `{"tool":"search_programs"}`),
			}
			if err := f.newExecutor().Execute(context.Background(), f.emitter, 1001, "话剧"); err != nil {
				t.Fatalf("运行返回错误: %v", err)
			}
			turns := f.turns.snapshot()
			if len(turns) != 1 {
				t.Fatalf("期望一轮问答，实际 %d 轮", len(turns))
			}
			got := turns[0].ExecutionTrace
			if len(got) != len(tt.wantTrace) {
				t.Fatalf("轨迹条数不符: got %d, want %d, trace=%+v", len(got), len(tt.wantTrace), got)
			}
			for i := range tt.wantTrace {
				if *got[i] != *tt.wantTrace[i] {
					t.Fatalf("第 %d 条轨迹不符: got %+v, want %+v", i, *got[i], *tt.wantTrace[i])
				}
			}
		})
	}
}

// TestAssistantRunLeaseLost 失权收口不写库，读回实际状态后按终态发帧
func TestAssistantRunLeaseLost(t *testing.T) {
	cases := []struct {
		name      string
		setup     func(*runFixture)
		wantFrame string
	}{
		{
			name:      "读回仍为运行中发执行权接管错误",
			wantFrame: "RUN_ERROR",
		},
		{
			name: "读回已正常结束发 RUN_FINISHED",
			setup: func(f *runFixture) {
				f.run.selectStatusOverride = enum.RunStatusFinished
			},
			wantFrame: "RUN_FINISHED",
		},
		{
			name: "读回已取消失权发 RUN_FINISHED",
			setup: func(f *runFixture) {
				f.run.selectStatusOverride = enum.RunStatusCancelled
			},
			wantFrame: "RUN_FINISHED",
		},
		{
			name: "读回异常终态发执行权接管错误",
			setup: func(f *runFixture) {
				f.run.selectStatusOverride = enum.RunStatusError
			},
			wantFrame: "RUN_ERROR",
		},
		{
			name: "读回状态失败发执行权接管错误",
			setup: func(f *runFixture) {
				f.run.selectErr = errors.New("读库失败")
			},
			wantFrame: "RUN_ERROR",
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture()
			if tt.setup != nil {
				tt.setup(f)
			}
			f.conv.leaseRowsSet = true
			f.conv.leaseRows = 0
			f.runner.block = true
			f.touchInterval = 2 * time.Millisecond

			done := make(chan error, 1)
			go func() { done <- f.newExecutor().Execute(context.Background(), f.emitter, 1001, "你好") }()

			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("失权收口不应返回错误，实际 %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("续租失权后应中断生成并返回")
			}

			if n := f.run.terminalCount(); n != 0 {
				t.Fatalf("失权不应写轮次终态，实际写入 %d 次", n)
			}
			frames := f.emitter.snapshot()
			if len(frames) < 1 {
				t.Fatalf("失权收口帧数不足: %v", frameNames(frames))
			}
			last := frames[len(frames)-1]
			if last.Name() != tt.wantFrame {
				t.Fatalf("末帧期望 %s，实际 %s", tt.wantFrame, last.Name())
			}
			if tt.wantFrame == "RUN_ERROR" {
				runErr, ok := last.(*vo.RunError)
				if !ok || runErr.Message != ClaimTakenMessage {
					t.Fatalf("末帧期望 RUN_ERROR(%s)，实际 %+v", ClaimTakenMessage, last)
				}
			} else if _, ok := last.(*vo.RunFinished); !ok {
				t.Fatalf("末帧期望 RUN_FINISHED，实际 %+v", last)
			}
		})
	}
}

func TestAssistantLoadHistorySkipsUnansweredTurn(t *testing.T) {
	f := newRunFixture()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.turns.turns = append(f.turns.turns,
		&entity.ConversationTurn{TurnId: "t-1", ConversationId: "conv-1", UserId: 1001, Question: "问题1", Answer: "回答1", CreatedAt: base.Add(time.Second)},
		&entity.ConversationTurn{TurnId: "t-2", ConversationId: "conv-1", UserId: 1001, Question: "问题2", CreatedAt: base.Add(2 * time.Second)},
		&entity.ConversationTurn{TurnId: "t-3", ConversationId: "conv-1", UserId: 1001, Question: "问题3", Answer: "回答3", CreatedAt: base.Add(3 * time.Second)},
	)

	pairs, err := f.newExecutor().loadHistory(testRunState(base.Add(-72 * time.Hour)))
	if err != nil {
		t.Fatalf("查询历史失败: %v", err)
	}
	if len(pairs) != 2 {
		t.Fatalf("未回答的轮次应被丢弃，实际 %d 组: %+v", len(pairs), pairs)
	}
	if pairs[0].User != "问题1" || pairs[0].Assistant != "回答1" || pairs[0].CreatedAt != utils.FormatDateTime(base.Add(time.Second)) {
		t.Fatalf("第一组问答错误: %+v", pairs[0])
	}
	if pairs[1].User != "问题3" || pairs[1].Assistant != "回答3" || pairs[1].CreatedAt != utils.FormatDateTime(base.Add(3*time.Second)) {
		t.Fatalf("第二组问答错误: %+v", pairs[1])
	}
	if n := f.turns.lastListLimit(); n != 3 {
		t.Fatalf("历史查询 limit 应为 3 轮，实际 %d", n)
	}
}

// TestLoadHistoryTurnLimit 历史注入受 History.Turns 条数上限约束，非正上限不注入
func TestLoadHistoryTurnLimit(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name         string
		historyTurns int
		wantUsers    []string
		wantTimes    []string
	}{
		{
			name:         "按配置条数取最近轮次",
			historyTurns: 2,
			wantUsers:    []string{"问题3", "问题4"},
			wantTimes:    []string{utils.FormatDateTime(base.Add(3 * time.Second)), utils.FormatDateTime(base.Add(4 * time.Second))},
		},
		{
			name:         "非正条数不注入",
			historyTurns: 0,
			wantUsers:    []string{},
			wantTimes:    []string{},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture()
			f.historyTurns = tt.historyTurns
			for i := int64(1); i <= 4; i++ {
				f.turns.turns = append(f.turns.turns, &entity.ConversationTurn{
					TurnId:         fmt.Sprintf("t-%d", i),
					ConversationId: "conv-1",
					UserId:         1001,
					Question:       fmt.Sprintf("问题%d", i),
					Answer:         fmt.Sprintf("回答%d", i),
					CreatedAt:      base.Add(time.Duration(i) * time.Second),
				})
			}

			pairs, err := f.newExecutor().loadHistory(testRunState(base.Add(-time.Hour)))
			if err != nil {
				t.Fatalf("查询历史失败: %v", err)
			}
			users := make([]string, 0, len(pairs))
			times := make([]string, 0, len(pairs))
			for _, pair := range pairs {
				users = append(users, pair.User)
				times = append(times, pair.CreatedAt)
			}
			if !slices.Equal(users, tt.wantUsers) {
				t.Fatalf("历史注入条数不符: 期望 %v，实际 %v", tt.wantUsers, users)
			}
			if !slices.Equal(times, tt.wantTimes) {
				t.Fatalf("历史注入时间不符: 期望 %v，实际 %v", tt.wantTimes, times)
			}
			if got := f.turns.lastListLimit(); got != tt.historyTurns {
				t.Fatalf("历史查询 limit 期望 %d，实际 %d", tt.historyTurns, got)
			}
		})
	}
}

// TestLoadHistoryProgramRefs 历史注入仅投影落库节目卡快照的 ID 与标题，回答文本保持干净
func TestLoadHistoryProgramRefs(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f := newRunFixture()
	f.turns.turns = append(f.turns.turns,
		&entity.ConversationTurn{
			TurnId: "t-1", ConversationId: "conv-1", UserId: 1001,
			Question: "推荐演出", Answer: "介绍两场", CreatedAt: base.Add(time.Second),
			ProgramCards: []*vo.ProgramCard{
				{ProgramCardBase: &vo.ProgramCardBase{ProgramId: 101, Title: "剧名A"}},
				{ProgramCardBase: &vo.ProgramCardBase{ProgramId: 102, Title: "剧名B"}},
			},
		},
		&entity.ConversationTurn{
			TurnId: "t-2", ConversationId: "conv-1", UserId: 1001,
			Question: "无卡提问", Answer: "纯文本回答", CreatedAt: base.Add(2 * time.Second),
		},
	)

	pairs, err := f.newExecutor().loadHistory(testRunState(base.Add(-72 * time.Hour)))
	if err != nil {
		t.Fatalf("查询历史失败: %v", err)
	}
	if len(pairs) != 2 {
		t.Fatalf("期望 2 组历史，实际 %d", len(pairs))
	}
	if pairs[0].Assistant != "介绍两场" {
		t.Fatalf("回答文本应保持干净，实际 %q", pairs[0].Assistant)
	}
	wantRefs := []*vo.ProgramRef{{ProgramId: "101", Title: "剧名A"}, {ProgramId: "102", Title: "剧名B"}}
	if len(pairs[0].ProgramRefs) != len(wantRefs) {
		t.Fatalf("节目引用条数 = %d, 期望 %d", len(pairs[0].ProgramRefs), len(wantRefs))
	}
	for i, ref := range wantRefs {
		if pairs[0].ProgramRefs[i].ProgramId != ref.ProgramId || pairs[0].ProgramRefs[i].Title != ref.Title {
			t.Fatalf("第 %d 条节目引用不符: got %+v, want %+v", i, pairs[0].ProgramRefs[i], ref)
		}
	}
	if len(pairs[1].ProgramRefs) != 0 {
		t.Fatalf("无快照轮次应无节目引用，实际 %+v", pairs[1].ProgramRefs)
	}
}

func TestResolveConversation(t *testing.T) {
	insertErr := errors.New("写入会话失败")
	queryErr := errors.New("查询会话失败")
	selectAfterInsertErr := errors.New("插入后回查会话失败")
	cases := []struct {
		name       string
		setup      func(*runFixture)
		wantId     string
		wantErr    error
		wantInsert int
		wantSelect int
	}{
		{
			name:       "首次发起按 userId 创建会话",
			wantId:     "id-1",
			wantInsert: 1,
			wantSelect: 2,
		},
		{
			name: "已有会话直接返回不插入",
			setup: func(f *runFixture) {
				f.conv.conversations["existing"] = &entity.Conversation{ConversationId: "existing", UserId: 1001}
			},
			wantId:     "existing",
			wantSelect: 1,
		},
		{
			name: "插入会话失败透传",
			setup: func(f *runFixture) {
				f.conv.insertErr = insertErr
			},
			wantErr:    insertErr,
			wantInsert: 1,
			wantSelect: 1,
		},
		{
			name: "首次查询失败不插入",
			setup: func(f *runFixture) {
				f.conv.selectErr = queryErr
			},
			wantErr:    queryErr,
			wantSelect: 1,
		},
		{
			name: "插入后回查失败透传",
			setup: func(f *runFixture) {
				f.conv.selectErrAfterInsert = selectAfterInsertErr
			},
			wantErr:    selectAfterInsertErr,
			wantInsert: 1,
			wantSelect: 2,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture()
			if tt.setup != nil {
				tt.setup(f)
			}
			conv, err := f.newExecutor().resolveConversation(context.Background(), 1001)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("期望错误 %v，实际 %v", tt.wantErr, err)
			}
			if tt.wantErr != nil {
				if conv != nil {
					t.Fatalf("失败时不应返回会话，实际 %+v", conv)
				}
			} else if conv.ConversationId != tt.wantId || conv.UserId != 1001 {
				t.Fatalf("会话解析不符: %+v", conv)
			}
			if f.conv.insertCalls != tt.wantInsert || f.conv.selectByUserCalls != tt.wantSelect {
				t.Fatalf("期望 insert=%d、select=%d 次，实际 %d/%d", tt.wantInsert, tt.wantSelect, f.conv.insertCalls, f.conv.selectByUserCalls)
			}
		})
	}
}

func TestRetentionWindowFiltering(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	retentionCutoff := now.Add(-72 * time.Hour)
	injectCutoff := now.Add(-30 * time.Minute)
	turn := func(id string, userId int64, question, answer string, createdAt time.Time) *entity.ConversationTurn {
		return &entity.ConversationTurn{
			TurnId: id, ConversationId: "conv-1", UserId: userId,
			Question: question, Answer: answer, CreatedAt: createdAt,
		}
	}
	cases := []struct {
		name          string
		turns         []*entity.ConversationTurn
		limit         int
		wantQuestions []string
		wantPairs     []string
		wantTimes     []string
	}{
		{
			name: "两类窗口边界分别过滤",
			turns: []*entity.ConversationTurn{
				turn("t-ret-out", 1001, "留存外", "旧回答", retentionCutoff.Add(-time.Second)),
				turn("t-ret-edge", 1001, "留存边界", "留存回答", retentionCutoff),
				turn("t-inj-out", 1001, "注入窗口外", "中间回答", injectCutoff.Add(-time.Second)),
				turn("t-inj-edge", 1001, "注入边界", "注入回答", injectCutoff),
				turn("t-in", 1001, "窗口内", "新回答", now.Add(-time.Minute)),
			},
			limit:         10,
			wantQuestions: []string{"留存边界", "注入窗口外", "注入边界", "窗口内"},
			wantPairs:     []string{"注入边界/注入回答", "窗口内/新回答"},
			wantTimes:     []string{utils.FormatDateTime(injectCutoff), utils.FormatDateTime(now.Add(-time.Minute))},
		},
		{
			name: "其他用户轮次不出现",
			turns: []*entity.ConversationTurn{
				turn("t-other", 2002, "他人", "他人回答", now.Add(-time.Minute)),
				turn("t-self", 1001, "本人", "本人回答", now.Add(-10*time.Second)),
			},
			limit:         10,
			wantQuestions: []string{"本人"},
			wantPairs:     []string{"本人/本人回答"},
			wantTimes:     []string{utils.FormatDateTime(now.Add(-10 * time.Second))},
		},
		{
			name: "消息列表 limit 截断且丢弃未收口回答",
			turns: []*entity.ConversationTurn{
				turn("t-1", 1001, "问题1", "回答1", now.Add(-3*time.Minute)),
				turn("t-2", 1001, "问题2", "", now.Add(-2*time.Minute)),
				turn("t-3", 1001, "问题3", "回答3", now.Add(-time.Minute)),
			},
			limit:         2,
			wantQuestions: []string{"问题2", "问题3"},
			// 历史注入受 History.Turns（夹具默认 3）约束，按创建时间升序并跳过未收口回答
			wantPairs: []string{"问题1/回答1", "问题3/回答3"},
			wantTimes: []string{utils.FormatDateTime(now.Add(-3 * time.Minute)), utils.FormatDateTime(now.Add(-time.Minute))},
		},
		{
			name: "非正 limit 的消息列表返回空",
			turns: []*entity.ConversationTurn{
				turn("t-1", 1001, "问题1", "回答1", now.Add(-time.Minute)),
			},
			limit:         0,
			wantQuestions: []string{},
			wantPairs:     []string{"问题1/回答1"},
			wantTimes:     []string{utils.FormatDateTime(now.Add(-time.Minute))},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture()
			f.turns.turns = append(f.turns.turns, tt.turns...)

			list, err := f.listMessages(context.Background(), 1001, tt.limit)
			if err != nil {
				t.Fatalf("消息列表查询失败: %v", err)
			}
			gotQuestions := make([]string, 0, len(list))
			for _, item := range list {
				gotQuestions = append(gotQuestions, item.Question)
			}
			if !slices.Equal(gotQuestions, tt.wantQuestions) {
				t.Fatalf("消息列表不符: 期望 %v，实际 %v", tt.wantQuestions, gotQuestions)
			}
			if got := f.turns.lastListSince(); !got.Equal(retentionCutoff) {
				t.Fatalf("消息列表留存下界期望 %v，实际 %v", retentionCutoff, got)
			}

			pairs, err := f.newExecutor().loadHistory(testRunState(injectCutoff))
			if err != nil {
				t.Fatalf("历史注入查询失败: %v", err)
			}
			gotPairs := make([]string, 0, len(pairs))
			gotTimes := make([]string, 0, len(pairs))
			for _, p := range pairs {
				gotPairs = append(gotPairs, p.User+"/"+p.Assistant)
				gotTimes = append(gotTimes, p.CreatedAt)
			}
			if !slices.Equal(gotPairs, tt.wantPairs) {
				t.Fatalf("历史注入不符: 期望 %v，实际 %v", tt.wantPairs, gotPairs)
			}
			if !slices.Equal(gotTimes, tt.wantTimes) {
				t.Fatalf("历史时间标注不符: 期望 %v，实际 %v", tt.wantTimes, gotTimes)
			}
			if got := f.turns.lastListSince(); !got.Equal(injectCutoff) {
				t.Fatalf("历史注入下界期望 %v，实际 %v", injectCutoff, got)
			}
		})
	}
}

func TestInsertTurnSoftCleanup(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cleanupErr := errors.New("软清理失败")
	cases := []struct {
		name              string
		injectWindow      time.Duration
		retentionWindow   time.Duration
		deleteErr         error
		wantCleanupCutoff time.Time
		wantRemaining     []string
		wantVisible       []string
	}{
		{
			name:              "留存窗口更大时按留存窗口软清理且边界保留",
			injectWindow:      30 * time.Minute,
			retentionWindow:   72 * time.Hour,
			wantCleanupCutoff: now.Add(-72 * time.Hour),
			wantRemaining:     []string{"边界", "中间", "窗口内", "本轮"},
		},
		{
			name:              "注入窗口更大时按注入窗口软清理",
			injectWindow:      72 * time.Hour,
			retentionWindow:   30 * time.Minute,
			wantCleanupCutoff: now.Add(-72 * time.Hour),
			wantRemaining:     []string{"边界", "中间", "窗口内", "本轮"},
			wantVisible:       []string{"窗口内", "本轮"},
		},
		{
			name:              "软清理失败不中断本轮写入",
			injectWindow:      30 * time.Minute,
			retentionWindow:   72 * time.Hour,
			deleteErr:         cleanupErr,
			wantCleanupCutoff: now.Add(-72 * time.Hour),
			wantRemaining:     []string{"窗口外", "边界", "中间", "窗口内", "本轮"},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newRunFixture()
			f.injectWindow = tt.injectWindow
			f.retentionWindow = tt.retentionWindow
			f.turns.deleteErr = tt.deleteErr
			f.turns.turns = append(f.turns.turns,
				&entity.ConversationTurn{TurnId: "t-out", UserId: 1001, Question: "窗口外", CreatedAt: now.Add(-73 * time.Hour)},
				&entity.ConversationTurn{TurnId: "t-edge", UserId: 1001, Question: "边界", Answer: "边界回答", CreatedAt: now.Add(-72 * time.Hour)},
				&entity.ConversationTurn{TurnId: "t-mid", UserId: 1001, Question: "中间", Answer: "中间回答", CreatedAt: now.Add(-time.Hour)},
				&entity.ConversationTurn{TurnId: "t-in", UserId: 1001, Question: "窗口内", Answer: "窗口内回答", CreatedAt: now.Add(-time.Minute)},
			)

			turn, err := f.newExecutor().insertTurn(testRunState(), "本轮")
			if err != nil {
				t.Fatalf("写入轮次失败: %v", err)
			}
			if turn.Question != "本轮" || turn.ConversationId != "conv-1" || turn.UserId != 1001 {
				t.Fatalf("本轮实体不符: %+v", turn)
			}
			if n := f.turns.deleteBeforeCalls(); n != 1 {
				t.Fatalf("期望软清理调用 1 次，实际 %d 次", n)
			}
			if got := f.turns.lastDeleteBefore(); !got.Equal(tt.wantCleanupCutoff) {
				t.Fatalf("软清理下界期望 %v，实际 %v", tt.wantCleanupCutoff, got)
			}
			got := make([]string, 0, len(f.turns.turns))
			for _, item := range f.turns.turns {
				got = append(got, item.Question)
			}
			if !slices.Equal(got, tt.wantRemaining) {
				t.Fatalf("保留轮次不符: 期望 %v，实际 %v", tt.wantRemaining, got)
			}
			if tt.wantVisible != nil {
				list, err := f.listMessages(context.Background(), 1001, 10)
				if err != nil {
					t.Fatalf("消息列表查询失败: %v", err)
				}
				visible := make([]string, 0, len(list))
				for _, item := range list {
					visible = append(visible, item.Question)
				}
				if !slices.Equal(visible, tt.wantVisible) {
					t.Fatalf("留存窗口可见轮次不符: 期望 %v，实际 %v", tt.wantVisible, visible)
				}
				pairs, err := f.newExecutor().loadHistory(testRunState(now.Add(-f.injectWindow)))
				if err != nil {
					t.Fatalf("历史注入查询失败: %v", err)
				}
				found := false
				for _, p := range pairs {
					if p.User == "中间" {
						found = true
					}
				}
				if !found {
					t.Fatalf("注入窗口内轮次仍应可注入，实际 %+v", pairs)
				}
			}
		})
	}
}

// newWriterFixture 组装执行器与可控仓储替身，时钟固定以便断言终态写入
func newWriterFixture() (*Executor, *fakeRunRepo) {
	repo := newFakeRunRepo()
	e := &Executor{
		runsRepo: repo,
		now: func() time.Time {
			return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		},
	}
	return e, repo
}

// TestRunTerminalWriterWriteTerminal 表驱动覆盖终态一次写入、取消走同一入口与写库错误
func TestRunTerminalWriterWriteTerminal(t *testing.T) {
	dbErr := errors.New("db down")
	cases := []struct {
		name      string
		status    enum.RunStatus
		finalText string
		steps     int32
		writeErr  error
	}{
		{name: "finished 写入终态与最终文本", status: enum.RunStatusFinished, finalText: "答案", steps: 3},
		{name: "error 写入异常终态与半截文本", status: enum.RunStatusError, finalText: "半截", steps: 2},
		{name: "cancelled 一次写入取消终态", status: enum.RunStatusCancelled, finalText: "半截", steps: 4},
		{name: "写库失败不读回且保留原意图状态", status: enum.RunStatusFinished, finalText: "答案", steps: 1, writeErr: dbErr},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			w, repo := newWriterFixture()
			repo.put(entity.NewAgentRun("run-1", "conv-1", 1001))
			if tt.writeErr != nil {
				repo.terminalErr = tt.writeErr
			}
			run := entity.NewAgentRun("run-1", "conv-1", 1001)

			w.writeTerminal(context.Background(), run, tt.status, tt.finalText, tt.steps)
			if n := repo.terminalCount(); n != 1 {
				t.Fatalf("期望终态写库 1 次，实际 %d 次", n)
			}
			if n := repo.selectCount(); n != 0 {
				t.Fatalf("一次写入成功不应读回，实际读回 %d 次", n)
			}
			if run.Status != tt.status || run.FinishedAt == nil {
				t.Fatalf("内存实体应标记终态与结束时间: %+v", run)
			}
			if tt.writeErr != nil {
				return
			}
			stored := repo.get("run-1")
			if stored == nil || stored.Status != tt.status {
				t.Fatalf("存储终态错误: %+v", stored)
			}
			if stored.FinalText == nil || *stored.FinalText != tt.finalText || stored.Steps != tt.steps {
				t.Fatalf("终态字段错误: %+v", stored)
			}
			if stored.FinishedAt == nil {
				t.Fatalf("终态应写入结束时间: %+v", stored)
			}
		})
	}
}

// TestRunTerminalWriterCASMissReadback 校验终态仅当 running 写入：0 行时读回数据库终态、同步内存实体且不改写已有终态
func TestRunTerminalWriterCASMissReadback(t *testing.T) {
	cases := []struct {
		name     string
		intended enum.RunStatus
		stored   enum.RunStatus
	}{
		{name: "已取消时返回 cancelled", intended: enum.RunStatusFinished, stored: enum.RunStatusCancelled},
		{name: "已异常结束时返回 error", intended: enum.RunStatusFinished, stored: enum.RunStatusError},
		{name: "已结束时取消返回 finished", intended: enum.RunStatusCancelled, stored: enum.RunStatusFinished},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			w, repo := newWriterFixture()
			existing := entity.NewAgentRun("run-1", "conv-1", 1001)
			existing.Status = tt.stored
			repo.put(existing)
			repo.terminalRowsSet = true
			repo.terminalRows = 0
			run := entity.NewAgentRun("run-1", "conv-1", 1001)

			w.writeTerminal(context.Background(), run, tt.intended, "半截", 2)
			if run.Status != tt.stored {
				t.Fatalf("内存实体应同步为读回终态 %s，实际 %s", tt.stored, run.Status)
			}
			if n := repo.terminalCount(); n != 1 {
				t.Fatalf("期望条件写入 1 次，实际 %d 次", n)
			}
			if n := repo.selectCount(); n != 1 {
				t.Fatalf("CAS 落空应读回 1 次，实际 %d 次", n)
			}
			stored := repo.get("run-1")
			if stored == nil || stored.Status != tt.stored {
				t.Fatalf("不应改写已有终态: %+v", stored)
			}
			if stored.FinalText != nil || stored.Steps != 0 {
				t.Fatalf("CAS 落空不应写入本轮终态字段: %+v", stored)
			}
		})
	}
}

// TestRunTerminalWriterReadbackErrReturnsIntended 读回失败时返回原意图状态且不向调用方抛错
func TestRunTerminalWriterReadbackErrReturnsIntended(t *testing.T) {
	w, repo := newWriterFixture()
	existing := entity.NewAgentRun("run-1", "conv-1", 1001)
	existing.Status = enum.RunStatusCancelled
	repo.put(existing)
	repo.terminalRowsSet = true
	repo.terminalRows = 0
	repo.selectErr = errors.New("读库失败")
	run := entity.NewAgentRun("run-1", "conv-1", 1001)

	w.writeTerminal(context.Background(), run, enum.RunStatusFinished, "答案", 2)
	if run.Status != enum.RunStatusFinished {
		t.Fatalf("内存实体应保持原意图终态，实际 %s", run.Status)
	}
}

func TestRunTerminalWriterReadStatus(t *testing.T) {
	w, repo := newWriterFixture()
	run := entity.NewAgentRun("run-1", "conv-1", 1001)
	repo.put(run)

	if err := w.readStatus(context.Background(), run); err != nil {
		t.Fatalf("ReadStatus 返回错误: %v", err)
	}
	if run.Status != enum.RunStatusRunning {
		t.Fatalf("期望实体同步为 running，实际 %s", run.Status)
	}

	stored := entity.NewAgentRun("run-1", "conv-1", 1001)
	stored.Status = enum.RunStatusCancelled
	repo.put(stored)
	if err := w.readStatus(context.Background(), run); err != nil {
		t.Fatalf("ReadStatus 返回错误: %v", err)
	}
	if run.Status != enum.RunStatusCancelled {
		t.Fatalf("期望实体同步为 cancelled，实际 %s", run.Status)
	}

	repo.selectErr = errorx.ErrRunNotFound
	if err := w.readStatus(context.Background(), run); !errors.Is(err, errorx.ErrRunNotFound) {
		t.Fatalf("期望透传 6003，实际 %v", err)
	}
}
