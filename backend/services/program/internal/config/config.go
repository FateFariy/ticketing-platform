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
	RocketMQ         mqconfig.Config      // 订单事件订阅配置
}

// Validate 聚合节目服务专属配置校验
func (c Config) Validate() error {
	if err := c.TagNormalize.Validate(); err != nil {
		return err
	}
	if err := c.ProgramCache.Validate(); err != nil {
		return err
	}
	if err := c.ProgramTypeCache.Validate(); err != nil {
		return err
	}
	if err := c.Image.Validate(); err != nil {
		return err
	}
	return c.RocketMQ.Validate()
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

// Validate 校验缓存过期时间必须大于 0
func (c ProgramCacheConf) Validate() error {
	if c.TTL <= 0 {
		return fmt.Errorf("program 配置非法: ProgramCache.TTL 必须大于 0")
	}
	return nil
}

// ProgramTypeCacheConf 类型缓存配置
type ProgramTypeCacheConf struct {
	TTL time.Duration `json:",default=5m"` // 类型节点缓存过期时间
}

// Validate 校验缓存过期时间必须大于 0
func (c ProgramTypeCacheConf) Validate() error {
	if c.TTL <= 0 {
		return fmt.Errorf("program 配置非法: ProgramTypeCache.TTL 必须大于 0")
	}
	return nil
}

// Validate 校验缓存过期时间必须大于 0
func (c TagNormalizeConf) Validate() error {
	if c.CacheTTL <= 0 {
		return fmt.Errorf("program 配置非法: TagNormalize.CacheTTL 必须大于 0")
	}
	return nil
}
