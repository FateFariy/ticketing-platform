package memory

import (
	"context"
	"strings"

	"github.com/swiftbit/ticketing-platform/pkg/logx"
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/entity"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/vo"
)

const (
	preferenceRecallLimit  = 10                   // 单轮注入与投影的偏好条数上限
	preferenceRecallHeader = "以下为历史偏好，与本轮冲突以本轮为准" // 注入块首行固定文案
)

// PreferenceReader 记忆读取能力契约
type PreferenceReader interface {
	// Recall 按用户读取最近偏好并合成注入块，读取失败返回空块
	Recall(ctx context.Context, userId int64) string

	// Tags 按用户读取偏好并投影为检索标签，读取失败返回 nil
	Tags(ctx context.Context, userId int64) []vo.TagCondition
}

// recallDimension 注入块的固定行序：记忆槽位与对应文案前缀
type recallDimension struct {
	slot  enum.Slot
	label string
}

// recallDimensions 注入块固定输出顺序：类型、场馆、艺人的正向与负向偏好
var recallDimensions = []recallDimension{
	{enum.SlotGenrePrefer, "类型偏好："},
	{enum.SlotGenreAvoid, "排除类型："},
	{enum.SlotVenuePrefer, "场馆偏好："},
	{enum.SlotVenueAvoid, "排除场馆："},
	{enum.SlotArtistPrefer, "艺人偏好："},
	{enum.SlotArtistAvoid, "排除艺人："},
}

// preferenceTagProjection 记忆槽位对应检索标签的维度与极性
type preferenceTagProjection struct {
	kind     enum.TagKind
	polarity enum.TagPolarity
}

// preferenceTagProjections 固定六键投影：三个正向槽位映射 include，三个负向槽位映射 exclude
var preferenceTagProjections = map[enum.Slot]preferenceTagProjection{
	enum.SlotGenrePrefer:  {enum.TagKindGenre, enum.TagPolarityInclude},
	enum.SlotGenreAvoid:   {enum.TagKindGenre, enum.TagPolarityExclude},
	enum.SlotVenuePrefer:  {enum.TagKindVenue, enum.TagPolarityInclude},
	enum.SlotVenueAvoid:   {enum.TagKindVenue, enum.TagPolarityExclude},
	enum.SlotArtistPrefer: {enum.TagKindArtist, enum.TagPolarityInclude},
	enum.SlotArtistAvoid:  {enum.TagKindArtist, enum.TagPolarityExclude},
}

// Recall 按用户读取最近偏好并合成注入块；读取失败返回空块
func (m *Manager) Recall(ctx context.Context, userId int64) string {
	preferences, err := m.preferences.ListUserPreferenceByUser(ctx, userId, preferenceRecallLimit)
	if err != nil {
		logx.Errorf("读取用户 %d 偏好失败: %v", userId, err)
		return ""
	}
	return UserPreferences(preferences).RecallBlock()
}

// Tags 按用户读取偏好并投影为检索标签；读取失败返回 nil
func (m *Manager) Tags(ctx context.Context, userId int64) []vo.TagCondition {
	preferences, err := m.preferences.ListUserPreferenceByUser(ctx, userId, preferenceRecallLimit)
	if err != nil {
		logx.Errorf("读取用户 %d 偏好失败: %v", userId, err)
		return nil
	}
	return UserPreferences(preferences).Project()
}

// UserPreferences 用户偏好事实集合，承载投影与召回渲染等集合级充血方法
type UserPreferences []*entity.UserPreference

// RecallBlock 按仓储返回顺序合成注入块，优先展示用户原话，原话为空回退规范值；
// 同维度多值以顿号连接，空维度不输出
func (u UserPreferences) RecallBlock() string {
	if len(u) == 0 {
		return ""
	}
	values := make(map[enum.Slot][]string, len(recallDimensions))
	for _, preference := range u {
		value := utils.Trim(preference.Value)
		if preference.SourceValue != nil {
			if source := utils.Trim(*preference.SourceValue); source != "" {
				value = source
			}
		}
		if value == "" {
			continue
		}
		values[preference.Slot] = append(values[preference.Slot], value)
	}
	lines := make([]string, 0, len(recallDimensions)+1)
	lines = append(lines, preferenceRecallHeader)
	for _, dimension := range recallDimensions {
		if len(values[dimension.slot]) == 0 {
			continue
		}
		lines = append(lines, dimension.label+strings.Join(values[dimension.slot], "、"))
	}
	if len(lines) == 1 {
		return ""
	}
	return strings.Join(lines, "\n")
}

// Project 把记忆偏好投影为检索标签：只取六个记忆槽位，跳过未知槽位与空取值，保持入参顺序
func (u UserPreferences) Project() []vo.TagCondition {
	if len(u) == 0 {
		return nil
	}
	tags := make([]vo.TagCondition, 0, len(u))
	for _, preference := range u {
		value := utils.Trim(preference.Value)
		if value == "" {
			continue
		}
		projection, ok := preferenceTagProjections[preference.Slot]
		if !ok {
			continue
		}
		tags = append(tags, vo.TagCondition{
			TagInput: vo.TagInput{
				Kind:     projection.kind,
				Value:    value,
				Polarity: projection.polarity,
			},
			Source: enum.TagSourceMemory,
		})
	}
	if len(tags) == 0 {
		return nil
	}
	return tags
}
