package persistence

import (
	"context"
	"fmt"

	"github.com/swiftbit/ticketing-platform/pkg/infra"
	"github.com/swiftbit/ticketing-platform/pkg/infra/cache"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/adapter"
	"github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"
)

const tagValuesKeyTemplate = "program:tag:values:%s" // 标签取值缓存 key，占 1 个维度

// CachedTagDictionary 内嵌 GORM 字典，按维度缓存目录取值
type CachedTagDictionary struct {
	*tagDictionaryImpl
	cache *cache.Client
}

var _ adapter.TagDictionary = (*CachedTagDictionary)(nil)

// NewCachedTagDictionary 构造带缓存的标签字典
func NewCachedTagDictionary(tx *infra.TxManager, cli *cache.Client) *CachedTagDictionary {
	return &CachedTagDictionary{
		tagDictionaryImpl: newTagDictionary(tx),
		cache:             cli,
	}
}

// ListTagValues 按维度读取目录取值：缓存故障时回源，空目录按有效空集合返回
func (c *CachedTagDictionary) ListTagValues(ctx context.Context, dimension enum.TagDimension) ([]string, error) {
	key := fmt.Sprintf(tagValuesKeyTemplate, dimension)
	var values []string
	err := c.cache.TakeCtxWithFallback(ctx, &values, key, func(val any) error {
		loaded, err := c.tagDictionaryImpl.ListTagValues(ctx, dimension)
		if err != nil {
			return err
		}
		*val.(*[]string) = loaded
		return nil
	})
	if err != nil {
		if c.cache.IsNotFound(err) {
			return []string{}, nil
		}
		return nil, err
	}
	if values == nil {
		return []string{}, nil
	}
	return values, nil
}
