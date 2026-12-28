package config

import (
	"fmt"
	"time"

	pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"
	mqconfig "github.com/swiftbit/ticketing-platform/pkg/infra/rocketmq"
)

// Config program 服务的运行时配置
type Config struct {
	pkgconfig.BaseConfig
	TagNormalize     TagNormalizeConf     // 标签归一配置
	ProgramCache     ProgramCacheConf     // 节目静态信息缓存配置
	ProgramTypeCache ProgramTypeCacheConf // 类型缓存配置
	Image            ImageConf            // 节目图片静态托管配置
	InventoryInit    InventoryInitConf    // 开售前节目库存定时初始化配置
	RocketMQ         mqconfig.BaseConfig  // RocketMQ 连接配置
	OrderEvents      mqconfig.TopicConfig // 订单事件订阅主题配置
}

// Validate 聚合节目服务专属配置校验
func (c Config) Validate() error {
	if c.Grpc.UserAddr == "" {
		return fmt.Errorf("program 配置非法: Grpc.UserAddr 不能为空")
	}
	if err := c.ProgramCache.Validate(); err != nil {
		return err
	}
	if err := c.Image.Validate(); err != nil {
		return err
	}
	if err := c.InventoryInit.Validate(); err != nil {
		return err
	}
	if err := c.RocketMQ.Validate(); err != nil {
		return err
	}
	return c.OrderEvents.Validate()
}

// ImageConf 节目图片静态托管配置
type ImageConf struct {
	Dir string `json:",default=static/uploads/programs"` // 图片文件目录，相对 backend/ 工作目录或绝对路径
}

// Validate 校验图片目录非空
func (c ImageConf) Validate() error {
	if c.Dir == "" {
		return fmt.Errorf("program 配置非法: Image.Dir 不能为空")
	}
	return nil
}

// TagNormalizeConf 标签归一配置
type TagNormalizeConf struct {
	CacheTTL time.Duration `json:",default=5m"` // 目录取值缓存过期时间
}

// ProgramCacheConf 节目静态信息缓存配置
type ProgramCacheConf struct {
	TTL         time.Duration `json:",default=5m"` // 命中值过期时间
	NotFoundTTL time.Duration `json:",default=1m"` // 不存在节目的负缓存过期时间
}

// Validate 校验负缓存过期时间必须大于 0
func (c ProgramCacheConf) Validate() error {
	if c.NotFoundTTL <= 0 {
		return fmt.Errorf("program 配置非法: ProgramCache.NotFoundTTL 必须大于 0")
	}
	return nil
}

// ProgramTypeCacheConf 类型缓存配置
type ProgramTypeCacheConf struct {
	TTL time.Duration `json:",default=5m"` // 类型节点缓存过期时间
}

// InventoryInitConf 开售前节目库存定时初始化配置
type InventoryInitConf struct {
	Interval  time.Duration `json:",default=24h"` // 调度周期，启动立即执行首轮后按固定间隔重复
	AheadDays int           `json:",default=5"`   // 开售前天数，窗口上界为 now.AddDate(0, 0, AheadDays)
}

// Validate 校验调度周期与开售前天数为正
func (c InventoryInitConf) Validate() error {
	if c.Interval <= 0 || c.AheadDays <= 0 {
		return fmt.Errorf("program 配置非法: InventoryInit.Interval/AheadDays 必须大于 0")
	}
	return nil
}
