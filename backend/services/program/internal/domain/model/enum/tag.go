// Package enum 定义 program 域的取值枚举
package enum

// TagDimension 标签维度
type TagDimension string

const (
	TagDimensionGenre  TagDimension = "genre"  // 类型维度
	TagDimensionVenue  TagDimension = "venue"  // 场馆维度
	TagDimensionArtist TagDimension = "artist" // 艺人维度
	TagDimensionCity   TagDimension = "city"   // 城市维度
)

// IsValid 判断维度是否属于标签归一支持的维度
func (d TagDimension) IsValid() bool {
	switch d {
	case TagDimensionGenre, TagDimensionVenue, TagDimensionArtist, TagDimensionCity:
		return true
	default:
		return false
	}
}
