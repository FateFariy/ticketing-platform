package persistence

import (
	"context"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
)

// TagDictionaryImpl 基于 GORM 的 TagDictionary 实现
type TagDictionaryImpl struct {
	*infra.TxManager
}

var _ adapter.TagDictionary = (*TagDictionaryImpl)(nil)

// tagValueRow JSON 维度展开后的单列取值行
type tagValueRow struct {
	TagValue string `gorm:"column:tag_value"`
}

// NewTagDictionary 构造目录标签字典
func NewTagDictionary(tx *infra.TxManager) *TagDictionaryImpl {
	return &TagDictionaryImpl{TxManager: tx}
}

// ListTagValues 按维度返回目录去重取值：只过滤 deleted = 0，保留下架节目
func (d *TagDictionaryImpl) ListTagValues(ctx context.Context, dimension enum.TagDimension) ([]string, error) {
	query, err := tagValueQuery(dimension)
	if err != nil {
		return nil, err
	}
	var rows []tagValueRow
	if err = d.DBWithContext(ctx).Raw(query, 0).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("查询 %s 维度标签取值: %w", dimension, err)
	}
	values := make([]string, 0, len(rows))
	for _, row := range rows {
		values = append(values, row.TagValue)
	}
	return values, nil
}

// tagValueQuery 按维度返回取值 SQL：非法维度直接报错且不产生 SQL
func tagValueQuery(dimension enum.TagDimension) (string, error) {
	switch dimension {
	case enum.TagDimensionGenre:
		return "SELECT DISTINCT jt.tag_value FROM `program` AS p " +
			"JOIN JSON_TABLE(p.genres, '$[*]' COLUMNS (tag_value VARCHAR(255) PATH '$')) AS jt " +
			"WHERE p.deleted = ? AND jt.tag_value <> ''", nil
	case enum.TagDimensionArtist:
		return "SELECT DISTINCT jt.tag_value FROM `program` AS p " +
			"JOIN JSON_TABLE(p.artists, '$[*]' COLUMNS (tag_value VARCHAR(255) PATH '$')) AS jt " +
			"WHERE p.deleted = ? AND jt.tag_value <> ''", nil
	case enum.TagDimensionVenue:
		return "SELECT DISTINCT venue AS tag_value FROM `program` WHERE deleted = ? AND venue <> ''", nil
	case enum.TagDimensionCity:
		return "SELECT DISTINCT city AS tag_value FROM `program` WHERE deleted = ? AND city <> ''", nil
	default:
		return "", fmt.Errorf("标签字典不支持的维度: %q", dimension)
	}
}
