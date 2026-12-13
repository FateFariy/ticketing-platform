// Package model 定义 program 服务的 GORM 行模型
package model

import (
	"time"

	"github.com/swiftbit/ticketing-platform/pkg/common"
)

// Program program 表行模型
type Program struct {
	common.Model
	Title           string         `gorm:"column:title;type:varchar(255)"`                     // 节目名称
	Description     string         `gorm:"column:description;type:text"`                       // 节目简介
	City            string         `gorm:"column:city;type:varchar(64)"`                       // 城市
	Venue           string         `gorm:"column:venue;type:varchar(128)"`                     // 场馆
	Genres          []string       `gorm:"column:genres;type:json;serializer:json"`            // 类型
	Artists         []string       `gorm:"column:artists;type:json;serializer:json"`           // 艺人
	Listed          int32          `gorm:"column:listed;type:tinyint"`                         // 0 下架 1 上架
	SaleStartTime   time.Time      `gorm:"column:sale_start_time;type:datetime"`               // 开售时间
	LimitPerUser    int32          `gorm:"column:limit_per_user;type:int"`                     // 节目级限购
	ImageUrl        string         `gorm:"column:image_url;type:varchar(512)"`                 // 节目海报图 URL
	DetailImageUrls []string       `gorm:"column:detail_image_urls;type:json;serializer:json"` // 详情图片地址数组
	MinPrice        common.Decimal `gorm:"column:min_price;type:decimal(10,2)"`                // 最低票价（元）
	MaxPrice        common.Decimal `gorm:"column:max_price;type:decimal(10,2)"`                // 最高票价（元）
}
