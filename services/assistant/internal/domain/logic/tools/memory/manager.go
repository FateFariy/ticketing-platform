// Package memory 实现长期记忆偏好的读取注入、检索投影、写入归一与冲突消解
package memory

import (
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
)

// Manager 记忆管理器：实现读取、投影、写入与遗忘契约
type Manager struct {
	preferences adapter.UserPreferenceRepository // 偏好仓储
	normalizer  adapter.TagNormalizer            // 标签归一端口，nil 表示归一不可用
	newId       func() string                    // 偏好 ID 生成器，缺省用 UUID
}

var (
	_ PreferenceReader = (*Manager)(nil)
	_ PreferenceWriter = (*Manager)(nil)
)

// NewManager 构造记忆管理器，偏好仓储缺失属于装配期错误；
// newId 为 nil 时缺省使用 UUID，normalizer 为 nil 时写入保留原值
func NewManager(preferences adapter.UserPreferenceRepository, normalizer adapter.TagNormalizer,
	newId func() string) *Manager {
	if newId == nil {
		newId = utils.GenerateUUIDWithoutHyphen
	}
	return &Manager{
		preferences: preferences,
		normalizer:  normalizer,
		newId:       newId,
	}
}
