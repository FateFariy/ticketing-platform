package memory

import (
	"reflect"
	"testing"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// TestMergeWrites 表驱动覆盖消解计划的归并、极性覆盖与对立槽位清理规则
func TestMergeWrites(t *testing.T) {
	cases := []struct {
		name        string
		writes      []*mergeWrite
		wantUpserts []*mergeWrite
		wantDeletes []*mergeDelete
	}{
		{
			name: "同值同极性只写一次",
			writes: []*mergeWrite{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑", Polarity: enum.PreferencePolarityPrefer},
				{Slot: enum.SlotGenrePrefer, Value: "悬疑", Polarity: enum.PreferencePolarityPrefer},
			},
			wantUpserts: []*mergeWrite{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑", Polarity: enum.PreferencePolarityPrefer},
			},
			wantDeletes: []*mergeDelete{
				{Slot: enum.SlotGenreAvoid, Value: "悬疑"},
			},
		},
		{
			name: "同值反极性覆盖并删对立槽位",
			writes: []*mergeWrite{
				{Slot: enum.SlotGenreAvoid, Value: "悬疑", Polarity: enum.PreferencePolarityAvoid},
			},
			wantUpserts: []*mergeWrite{
				{Slot: enum.SlotGenreAvoid, Value: "悬疑", Polarity: enum.PreferencePolarityAvoid},
			},
			wantDeletes: []*mergeDelete{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
			},
		},
		{
			name: "同槽位新值只新增且不删除同槽既有值",
			writes: []*mergeWrite{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑", Polarity: enum.PreferencePolarityPrefer},
				{Slot: enum.SlotGenrePrefer, Value: "话剧", Polarity: enum.PreferencePolarityPrefer},
			},
			wantUpserts: []*mergeWrite{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑", Polarity: enum.PreferencePolarityPrefer},
				{Slot: enum.SlotGenrePrefer, Value: "话剧", Polarity: enum.PreferencePolarityPrefer},
			},
			wantDeletes: []*mergeDelete{
				{Slot: enum.SlotGenreAvoid, Value: "悬疑"},
				{Slot: enum.SlotGenreAvoid, Value: "话剧"},
			},
		},
		{
			name: "先正向后负向同值只保留最后一条",
			writes: []*mergeWrite{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑", Polarity: enum.PreferencePolarityPrefer},
				{Slot: enum.SlotGenreAvoid, Value: "悬疑", Polarity: enum.PreferencePolarityAvoid},
			},
			wantUpserts: []*mergeWrite{
				{Slot: enum.SlotGenreAvoid, Value: "悬疑", Polarity: enum.PreferencePolarityAvoid},
			},
			wantDeletes: []*mergeDelete{
				{Slot: enum.SlotGenrePrefer, Value: "悬疑"},
			},
		},
		{
			name: "先负向后正向同值只保留最后一条",
			writes: []*mergeWrite{
				{Slot: enum.SlotVenueAvoid, Value: "上海大剧院", Polarity: enum.PreferencePolarityAvoid},
				{Slot: enum.SlotVenuePrefer, Value: "上海大剧院", Polarity: enum.PreferencePolarityPrefer},
			},
			wantUpserts: []*mergeWrite{
				{Slot: enum.SlotVenuePrefer, Value: "上海大剧院", Polarity: enum.PreferencePolarityPrefer},
			},
			wantDeletes: []*mergeDelete{
				{Slot: enum.SlotVenueAvoid, Value: "上海大剧院"},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan := mergeWrites(c.writes)
			if !reflect.DeepEqual(plan.upserts, c.wantUpserts) {
				t.Fatalf("写入计划不符:\n got  %+v\n want %+v", plan.upserts, c.wantUpserts)
			}
			if !reflect.DeepEqual(plan.deletes, c.wantDeletes) {
				t.Fatalf("删除计划不符:\n got  %+v\n want %+v", plan.deletes, c.wantDeletes)
			}
		})
	}
}
