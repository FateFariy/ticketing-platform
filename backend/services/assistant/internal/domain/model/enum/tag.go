// Package enum 定义 assistant 域的取值枚举
package enum

// TagKind 标签种类
type TagKind string

const (
	TagKindGenre  TagKind = "genre"  // 类型标签
	TagKindVenue  TagKind = "venue"  // 场馆标签
	TagKindArtist TagKind = "artist" // 艺人标签
	TagKindCity   TagKind = "city"   // 城市标签
)

// IsNormalizable 判断标签维度是否参与检索入口归一
func (k TagKind) IsNormalizable() bool {
	switch k {
	case TagKindGenre, TagKindVenue, TagKindArtist:
		return true
	default:
		return false
	}
}

// TagPolarity 标签极性：包含或排除
type TagPolarity string

const (
	TagPolarityInclude TagPolarity = "include" // 命中标签时保留
	TagPolarityExclude TagPolarity = "exclude" // 命中标签时排除
)

// TagSource 标签来源
type TagSource string

const (
	TagSourceConversation TagSource = "conversation" // 来自本轮对话
	TagSourceMemory       TagSource = "memory"       // 来自用户记忆
)
