package run

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// TestAssistantRunWorkingMemoryCommit 表驱动验证工作记忆的成功收口提交与非提交关键分支
func TestAssistantRunWorkingMemoryCommit(t *testing.T) {
	newInitial := func() *vo.WorkingMemory {
		return &vo.WorkingMemory{
			Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
			SearchedProgramIds: []int64{101},
			UpdatedAt:          "2026-01-01 07:00:00",
		}
	}
	simulateSearch := func(ctx context.Context) {
		session := adapter.WorkingMemorySessionFrom(ctx)
		if session == nil {
			panic("本轮未注入工作记忆会话")
		}
		session.Record([]int64{201, 202}, &vo.WorkingMemorySpec{City: []string{"上海"}})
	}
	cases := []struct {
		name       string
		setup      func(*runFixture)
		wantErr    error
		wantLoads  int
		wantSaves  int
		wantStatus enum.RunStatus
		wantSaved  *vo.WorkingMemory
	}{
		{
			name: "成功收口提交候选工作记忆",
			setup: func(f *runFixture) {
				f.workingMem.data["id-1"] = newInitial()
				f.runner.onRun = simulateSearch
				f.runner.text = "回答"
			},
			wantLoads:  1,
			wantSaves:  1,
			wantStatus: enum.RunStatusFinished,
			wantSaved: &vo.WorkingMemory{
				Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
				SearchedProgramIds: []int64{101, 201, 202},
				UpdatedAt:          "2026-01-01 08:00:00",
			},
		},
		{
			name: "加载失败返回错误且不建轮次不推流",
			setup: func(f *runFixture) {
				f.workingMem.loadErr = errors.New("读取工作记忆失败")
				f.runner.onRun = simulateSearch
			},
			wantErr:   common.ErrUnavailable,
			wantLoads: 1,
			wantSaves: 0,
		},
		{
			name: "存储未装配按能力关闭正常完成一轮",
			setup: func(f *runFixture) {
				f.workingMemoryStore = nil
				f.workingMemoryStore = nil
				f.runner.text = "回答"
			},
			wantLoads:  0,
			wantSaves:  0,
			wantStatus: enum.RunStatusFinished,
		},
		{
			name: "取消轮次不提交",
			setup: func(f *runFixture) {
				f.workingMem.data["id-1"] = newInitial()
				f.runner.onRun = simulateSearch
				f.runner.text = "半截"
				f.runner.err = context.Canceled
			},
			wantLoads:  1,
			wantSaves:  0,
			wantStatus: enum.RunStatusCancelled,
		},
		{
			name: "本轮无检索不提交",
			setup: func(f *runFixture) {
				f.workingMem.data["id-1"] = newInitial()
			},
			wantLoads:  1,
			wantSaves:  0,
			wantStatus: enum.RunStatusFinished,
		},
		{
			name: "提交失败不影响终态与回答",
			setup: func(f *runFixture) {
				f.workingMem.data["id-1"] = newInitial()
				f.workingMem.saveErr = errors.New("写入工作记忆失败")
				f.runner.onRun = simulateSearch
				f.runner.text = "回答"
			},
			wantLoads:  1,
			wantSaves:  1,
			wantStatus: enum.RunStatusFinished,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newRunFixture()
			if c.setup != nil {
				c.setup(f)
			}
			err := f.newExecutor().Execute(context.Background(), f.emitter, 1001, "你好")
			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("期望返回错误 %v，实际 %v", c.wantErr, err)
				}
				if stored := f.run.get("id-2"); stored != nil {
					t.Fatalf("加载失败不应创建轮次记录: %+v", stored)
				}
				if frames := f.emitter.snapshot(); len(frames) != 0 {
					t.Fatalf("加载失败不应推送任何帧: %+v", frames)
				}
				if turns := f.turns.snapshot(); len(turns) != 0 {
					t.Fatalf("加载失败不应落本轮轮次: %+v", turns)
				}
				if loads, saves := f.workingMem.counts(); loads != c.wantLoads || saves != 0 {
					t.Fatalf("加载失败应 load=%d、save=0，实际 load=%d、save=%d", c.wantLoads, loads, saves)
				}
				return
			}
			if err != nil {
				t.Fatalf("运行返回错误: %v", err)
			}
			loads, saves := f.workingMem.counts()
			if loads != c.wantLoads || saves != c.wantSaves {
				t.Fatalf("期望 load=%d、save=%d，实际 load=%d、save=%d", c.wantLoads, c.wantSaves, loads, saves)
			}
			if stored := f.run.get("id-2"); stored == nil || stored.Status != c.wantStatus {
				t.Fatalf("轮次终态期望 %s，实际 %+v", c.wantStatus, stored)
			}
			frames := f.emitter.snapshot()
			if len(frames) < 2 {
				t.Fatalf("收口帧数不足: %v", frameNames(frames))
			}
			finished, ok := frames[len(frames)-1].(*vo.RunFinished)
			if !ok || finished.Type != vo.EventRunFinished {
				t.Fatalf("末帧期望 RUN_FINISHED，实际 %+v", frames[len(frames)-1])
			}
			if c.wantSaved != nil {
				got := f.workingMem.saved
				if got == nil || !reflect.DeepEqual(*got, *c.wantSaved) {
					t.Fatalf("提交的工作记忆不符: got %+v want %+v", got, c.wantSaved)
				}
				input := f.runner.inputSnapshot()
				if input == nil || !strings.Contains(input.WorkingMemoryBlock, `"city":["上海"]`) ||
					!strings.Contains(input.WorkingMemoryBlock, `- searchedProgramIds：[101]`) {
					t.Fatalf("RunInput 未注入初始工作记忆块: %+v", input)
				}
				if len(f.turns.snapshot()) != 1 || f.turns.snapshot()[0].Answer == "" {
					t.Fatalf("正常收口应补写回答: %+v", f.turns.snapshot())
				}
			}
		})
	}
}

// TestRunWorkingMemoryManager_Load 表驱动验证加载的成功、空存储与失败分支
func TestRunWorkingMemoryManager_Load(t *testing.T) {
	initial := &vo.WorkingMemory{
		Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
		SearchedProgramIds: []int64{101},
		UpdatedAt:          "2026-01-01 07:00:00",
	}
	now := func() time.Time { return time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC) }
	cases := []struct {
		name    string
		store   *fakeWorkingMemoryStore
		wantErr error
		want    *vo.WorkingMemory
	}{
		{
			name:  "命中快照",
			store: &fakeWorkingMemoryStore{data: map[string]*vo.WorkingMemory{"id-1": initial}},
			want:  initial,
		},
		{
			name:  "未命中返回空快照",
			store: &fakeWorkingMemoryStore{data: map[string]*vo.WorkingMemory{}},
		},
		{
			name:    "加载失败返回 ErrUnavailable",
			store:   &fakeWorkingMemoryStore{loadErr: errors.New("读取失败")},
			wantErr: common.ErrUnavailable,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newRunWorkingMemoryManager(c.store, now)
			session, err := m.Load(context.Background(), "id-1")
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("期望错误 %v，实际 %v", c.wantErr, err)
			}
			if c.wantErr != nil {
				return
			}
			got := m.Snapshot(session)
			if c.want == nil {
				if got != nil {
					t.Fatalf("期望空快照，实际 %+v", got)
				}
				return
			}
			if got == nil || !reflect.DeepEqual(*got, *c.want) {
				t.Fatalf("快照不符: got %+v want %+v", got, c.want)
			}
		})
	}
}

// TestRunWorkingMemoryManager_InjectContext 验证会话经上下文注入后可读回同一实例
func TestRunWorkingMemoryManager_InjectContext(t *testing.T) {
	store := &fakeWorkingMemoryStore{data: map[string]*vo.WorkingMemory{}}
	m := newRunWorkingMemoryManager(store, func() time.Time { return time.Now() })
	session, err := m.Load(context.Background(), "id-1")
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	got := adapter.WorkingMemorySessionFrom(m.InjectContext(context.Background(), session))
	if got == nil {
		t.Fatal("上下文未注入工作记忆会话")
	}
	got.Record([]int64{201}, &vo.WorkingMemorySpec{City: []string{"北京"}})
	if m.Snapshot(session) != nil {
		t.Fatal("Record 不应改变 Run 开始前加载的快照")
	}
}

// TestRunWorkingMemoryManager_Commit 表驱动验证提交、候选无变化、无检索与能力关闭分支
func TestRunWorkingMemoryManager_Commit(t *testing.T) {
	initial := &vo.WorkingMemory{
		Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
		SearchedProgramIds: []int64{101},
		UpdatedAt:          "2026-01-01 07:00:00",
	}
	now := func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	cases := []struct {
		name      string
		store     *fakeWorkingMemoryStore
		setup     func(*adapter.WorkingMemorySession)
		wantSaves int
		wantSaved *vo.WorkingMemory
	}{
		{
			name:  "无存储能力关闭不写",
			store: nil,
			setup: func(session *adapter.WorkingMemorySession) {
				session.Record([]int64{201}, &vo.WorkingMemorySpec{City: []string{"上海"}})
			},
		},
		{
			name:  "未加载不写",
			store: &fakeWorkingMemoryStore{data: map[string]*vo.WorkingMemory{"id-1": initial}},
		},
		{
			name:  "本轮无检索不写",
			store: &fakeWorkingMemoryStore{data: map[string]*vo.WorkingMemory{"id-1": initial}},
			setup: func(session *adapter.WorkingMemorySession) {
				session.Record(nil, nil)
			},
		},
		{
			name:  "候选相对初始无变化不写",
			store: &fakeWorkingMemoryStore{data: map[string]*vo.WorkingMemory{"id-1": initial}},
			setup: func(session *adapter.WorkingMemorySession) {
				session.Record([]int64{101}, &vo.WorkingMemorySpec{City: []string{"上海"}})
			},
		},
		{
			name:  "候选变化提交并写入更新时间",
			store: &fakeWorkingMemoryStore{data: map[string]*vo.WorkingMemory{"id-1": initial}},
			setup: func(session *adapter.WorkingMemorySession) {
				session.Record([]int64{201}, &vo.WorkingMemorySpec{City: []string{"上海"}})
			},
			wantSaves: 1,
			wantSaved: &vo.WorkingMemory{
				Spec:               vo.WorkingMemorySpec{City: []string{"上海"}},
				SearchedProgramIds: []int64{101, 201},
				UpdatedAt:          "2026-01-01 08:00:00",
			},
		},
		{
			name:  "保存失败只记日志",
			store: &fakeWorkingMemoryStore{data: map[string]*vo.WorkingMemory{"id-1": initial}, saveErr: errors.New("写入失败")},
			setup: func(session *adapter.WorkingMemorySession) {
				session.Record([]int64{201}, &vo.WorkingMemorySpec{City: []string{"上海"}})
			},
			wantSaves: 1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var store adapter.WorkingMemoryStore
			if c.store != nil {
				store = c.store
			}
			m := newRunWorkingMemoryManager(store, now)
			var session *adapter.WorkingMemorySession
			if c.store != nil {
				var err error
				if session, err = m.Load(context.Background(), "id-1"); err != nil {
					t.Fatalf("加载失败: %v", err)
				}
			} else {
				session = adapter.NewWorkingMemorySession(initial)
			}
			if c.setup != nil {
				c.setup(session)
			}
			m.Commit(context.Background(), "id-1", session)
			if c.store == nil {
				return
			}
			_, saves := c.store.counts()
			if saves != c.wantSaves {
				t.Fatalf("期望 save=%d，实际 %d", c.wantSaves, saves)
			}
			if c.wantSaved != nil {
				got := c.store.saved
				if got == nil || !reflect.DeepEqual(*got, *c.wantSaved) {
					t.Fatalf("提交的工作记忆不符: got %+v want %+v", got, c.wantSaved)
				}
			}
		})
	}
}

// TestRunWorkingMemoryManager_FormatBlock 验证工作记忆格式化内容与空快照行为
func TestRunWorkingMemoryManager_FormatBlock(t *testing.T) {
	empty := newRunWorkingMemoryManager(nil, func() time.Time { return time.Now() })
	if got := empty.FormatBlock(nil); got != "" {
		t.Fatalf("无工作记忆应返回空串，实际 %q", got)
	}
	wm := &vo.WorkingMemory{
		Spec: vo.WorkingMemorySpec{
			Query:             "话剧",
			City:              []string{"上海"},
			UnrestrictedKinds: []enum.TagKind{enum.TagKindGenre},
		},
		SearchedProgramIds: []int64{11, 22},
	}
	store := &fakeWorkingMemoryStore{data: map[string]*vo.WorkingMemory{"id-1": wm}}
	m := newRunWorkingMemoryManager(store, func() time.Time { return time.Now() })
	session, err := m.Load(context.Background(), "id-1")
	if err != nil {
		t.Fatalf("加载失败: %v", err)
	}
	got := m.FormatBlock(session)
	wants := []string{
		"【会话工作记忆】上一轮生效条件仅供参考，以本轮用户最新表达为准",
		`- 上次生效条件：{"query":"话剧","city":["上海"],"tags":null,"unrestrictedKinds":["genre"]}`,
		`- unrestrictedKinds：["genre"]`,
		`- searchedProgramIds：[11,22]`,
	}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Fatalf("工作记忆块缺少 %q，实际: %s", want, got)
		}
	}
}
