package config

import (
	"fmt"
	"time"

	pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"
)

// maxTagCacheTTL 标签归一取值缓存的过期时间上限
const maxTagCacheTTL = time.Hour

// Config program 服务的运行时配置
type Config struct {
	pkgconfig.BaseConfig
	TagNormalize TagNormalizeConf // 标签归一配置
}

// TagNormalizeConf 标签归一配置
type TagNormalizeConf struct {
	CacheTTL time.Duration `json:",default=5m"` // 目录取值缓存过期时间，上限 1h
}

// Validate 校验缓存过期时间：必须大于 0 且不超过上限
func (c TagNormalizeConf) Validate() error {
	if c.CacheTTL <= 0 {
		return fmt.Errorf("program 配置非法: TagNormalize.CacheTTL 必须大于 0")
	}
	if c.CacheTTL > maxTagCacheTTL {
		return fmt.Errorf("program 配置非法: TagNormalize.CacheTTL 不能超过 %s", maxTagCacheTTL)
	}
	return nil
}
