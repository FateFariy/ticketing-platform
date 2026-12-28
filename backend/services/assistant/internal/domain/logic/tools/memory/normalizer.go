package memory

import (
	"context"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

// PreferenceNormalizer 偏好取值归一器：持有标签归一端口，端口为 nil 时跳过归一并保留请求原值
type PreferenceNormalizer struct {
	normalizer adapter.TagNormalizer // 标签归一端口
}

// normalizeResult 单条取值的统一归一结果，与入参等长；
// 空取值与无标签维度的项跳过归一并占位（candidates 为空、failed=false）
type normalizeResult struct {
	draft      *PreferenceDraft
	candidates []string
	failed     bool
}

// normalizeEntry 单条待归一取值
type normalizeEntry struct {
	index int          // 在 entries 切片中的位置
	kind  enum.TagKind // 标签维度
	value string       // 待归一取值
}

// normalizeOutcome 单条取值的归一候选，failed 表示该维度调用失败
type normalizeOutcome struct {
	candidates []string // 规范候选，空表示无候选
	failed     bool     // 该维度归一调用失败
}

// normalizeValues 统一归一入口：按标签维度批量归一，返回与 drafts 等长的归一结果；空取值与无标签维度的项跳过归一并占位；
// 端口整体失败返回 error
func (n *PreferenceNormalizer) normalizeValues(ctx context.Context, drafts []*PreferenceDraft) ([]normalizeResult, error) {
	results := make([]normalizeResult, len(drafts))
	entries := make([]*normalizeEntry, 0, len(drafts))
	origins := make([]int, 0, len(drafts))
	for i, draft := range drafts {
		results[i].draft = draft
		if draft.Value == "" || draft.Slot.TagKind() == "" {
			continue
		}
		entries = append(entries, &normalizeEntry{index: len(entries), kind: draft.Slot.TagKind(), value: draft.Value})
		origins = append(origins, i)
	}
	outcomes, err := n.normalizeByKind(ctx, entries)
	if err != nil {
		return nil, err
	}
	for i, outcome := range outcomes {
		results[origins[i]].candidates = outcome.candidates
		results[origins[i]].failed = outcome.failed
	}
	return results, nil
}

// normalizeByKind 一次请求按维度批量归一；单组失败只标记该组，端口整体失败返回 error；缺少归一端口时以请求原值作为唯一候选
func (n *PreferenceNormalizer) normalizeByKind(ctx context.Context, entries []*normalizeEntry) ([]*normalizeOutcome, error) {
	outcomes := make([]*normalizeOutcome, len(entries))
	if n.normalizer == nil {
		for i, entry := range entries {
			outcomes[i] = &normalizeOutcome{candidates: []string{entry.value}}
		}
		return outcomes, nil
	}
	if len(entries) == 0 {
		return outcomes, nil
	}
	groups := utils.GroupBy(entries, func(entry *normalizeEntry) (enum.TagKind, *normalizeEntry) {
		return entry.kind, entry
	})
	items := make([]*vo.TagNormalizeItem, 0, len(groups))
	for kind, group := range groups {
		items = append(items, &vo.TagNormalizeItem{
			Kind:   kind,
			Values: utils.Map(group, func(entry *normalizeEntry) string { return entry.value }),
		})
	}
	results, err := n.normalizer.NormalizeTags(ctx, items)
	if err != nil {
		return nil, fmt.Errorf("归一 %d 组标签失败: %w", len(items), err)
	}
	for _, result := range results {
		group := groups[result.Kind]
		if result.Err != "" {
			logx.Errorf("记忆归一失败 kind=%s: %s", result.Kind, result.Err)
			for _, entry := range group {
				outcomes[entry.index] = &normalizeOutcome{failed: true}
			}
			continue
		}
		for j, entry := range group {
			outcomes[entry.index] = &normalizeOutcome{candidates: result.Candidates[j]}
		}
	}
	return outcomes, nil
}
