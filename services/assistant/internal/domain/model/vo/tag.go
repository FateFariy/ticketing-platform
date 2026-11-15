package vo

import (
	"strings"

	"github.com/swiftbit/ticketing-platform/pkg/utils"
	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// TagInput 模型可见的标签入参，schema 中不包含来源
type TagInput struct {
	Kind     enum.TagKind     `json:"kind"`     // 标签维度：genre/venue/artist
	Value    string           `json:"value"`    // 标签取值
	Polarity enum.TagPolarity `json:"polarity"` // 极性：include/exclude
}

// Key 生成标签去重键：维度 + 忽略大小写并去空白的取值
func (t TagInput) Key() string {
	return string(t.Kind) + "\x00" + strings.ToLower(utils.Trim(t.Value))
}

// TagCondition 服务端装配后的标签条件，来源由服务端补齐
type TagCondition struct {
	TagInput
	Source enum.TagSource `json:"source"` // 来源：conversation/memory
}
