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
	Source     enum.TagSource `json:"source"` // 来源：conversation/memory
	MatchValue string         `json:"-"`      // 内部匹配值：维度归一后的目录规范值，空表示回退 Value
}

// Match 返回标签的内部匹配取值：MatchValue 非空取它，否则取去空白后的原话
func (t TagCondition) Match() string {
	if t.MatchValue != "" {
		return t.MatchValue
	}
	return utils.Trim(t.Value)
}

// Key 生成标签条件的去重键：维度 + 忽略大小写并去空白的匹配取值
func (t TagCondition) Key() string {
	return string(t.Kind) + "\x00" + strings.ToLower(t.Match())
}

// TagNormalizeItem 单维度待归一取值
type TagNormalizeItem struct {
	Kind   enum.TagKind // 标签维度
	Values []string     // 该维度待归一取值
}

// TagNormalizeItemResult 单维度归一结果，Err 非空表示该维度归一失败
type TagNormalizeItemResult struct {
	Kind       enum.TagKind // 标签维度
	Candidates [][]string   // 与同组 Values 等长的候选列表
	Err        string       // 该维度归一失败的错误文本
}
