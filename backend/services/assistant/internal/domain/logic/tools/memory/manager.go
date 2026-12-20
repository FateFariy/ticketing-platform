// Package memory 实现长期记忆偏好的读取注入、检索投影、写入归一与冲突消解
package memory

import (
	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/adapter"
)

// Manager 记忆管理器：实现读取、投影、写入与遗忘契约
type Manager struct {
	repo       adapter.UserPreferenceRepository // 偏好仓储
	normalizer *PreferenceNormalizer            // 取值归一器，其端口为 nil 时归一不可用
	newId      func() string                    // 偏好 ID 生成器，缺省用 UUID
}

var (
	_ PreferenceReader = (*Manager)(nil)
	_ PreferenceWriter = (*Manager)(nil)
)

// NewManager 构造记忆管理器，偏好仓储等必选依赖由装配入口保证非 nil；
// newId 为 nil 时缺省使用 UUID，normalizer 为 nil 时写入保留原值
func NewManager(repo adapter.UserPreferenceRepository, normalizer adapter.TagNormalizer,
	newId func() string) *Manager {
	if newId == nil {
		newId = utils.GenerateUUIDWithoutHyphen
	}
	return &Manager{
		repo:       repo,
		normalizer: &PreferenceNormalizer{normalizer: normalizer},
		newId:      newId,
	}
}
