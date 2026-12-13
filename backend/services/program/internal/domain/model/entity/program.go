// Package entity 定义 program 领域实体
package entity

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// Program 节目实体，genres / artists 直接映射 JSON 数组列
type Program struct {
	ID              int64          `gorm:"column:id"`                                // 节目 ID
	Title           string         `gorm:"column:title"`                             // 节目名称
	Description     string         `gorm:"column:description"`                       // 节目简介
	City            string         `gorm:"column:city"`                              // 城市
	Venue           string         `gorm:"column:venue"`                             // 场馆
	Genres          []string       `gorm:"column:genres;serializer:json"`            // 类型标签
	Artists         []string       `gorm:"column:artists;serializer:json"`           // 艺人标签
	Listed          int32          `gorm:"column:listed"`                            // 0 下架 1 上架
	SaleStartTime   time.Time      `gorm:"column:sale_start_time"`                   // 开售时间
	LimitPerUser    int32          `gorm:"column:limit_per_user"`                    // 节目级限购，0 不限
	ImageUrl        string         `gorm:"column:image_url"`                         // 节目海报图 URL
	DetailImageUrls []string       `gorm:"column:detail_image_urls;serializer:json"` // 详情图片地址数组
	MinPrice        common.Decimal `gorm:"column:min_price"`                         // 最低票价（元）
	MaxPrice        common.Decimal `gorm:"column:max_price"`                         // 最高票价（元）
}
