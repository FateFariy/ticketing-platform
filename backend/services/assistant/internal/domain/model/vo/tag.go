package vo

import (
	"strings"

	"github.com/swiftbit/ticketing-platform/services/assistant/internal/domain/model/enum"
)

// TagFilter 领域内部的标签条件：维度、取值与极性，来源由服务端补齐
type TagFilter struct {
	Kind     enum.TagKind     `json:"kind"`     // 标签维度：genre/venue/artist
	Value    string           `json:"value"`    // 标签取值
	Polarity enum.TagPolarity `json:"polarity"` // 极性：include/exclude
}

// Key 生成标签去重键：维度 + 忽略大小写的取值；模型入参字符串字段均已在工具层去除首尾空白
func (t TagFilter) Key() string {
	return string(t.Kind) + "\x00" + strings.ToLower(t.Value)
}

// TagCondition 服务端装配后的标签条件，来源由服务端补齐
type TagCondition struct {
	TagFilter
	Source     enum.TagSource `json:"source"` // 来源：conversation/memory
	MatchValue string         `json:"-"`      // 内部匹配值：维度归一后的目录规范值，空表示回退 Value
}

// Match 返回标签的内部匹配取值：MatchValue 非空取它，否则取原话
func (t TagCondition) Match() string {
	if t.MatchValue != "" {
		return t.MatchValue
	}
	return t.Value
}

// Key 生成标签条件的去重键：维度 + 忽略大小写的匹配取值
func (t TagCondition) Key() string {
	return string(t.Kind) + "\x00" + strings.ToLower(t.Match())
}

// IsMemoryArtist 判断标签是否为艺人维度的记忆偏好
func (t TagCondition) IsMemoryArtist() bool {
	return t.Kind == enum.TagKindArtist && t.Source == enum.TagSourceMemory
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
