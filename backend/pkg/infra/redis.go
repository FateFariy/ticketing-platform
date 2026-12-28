package infra

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// RedisConf Redis 连接配置。
type RedisConf struct {
	Addr     string `json:",default=127.0.0.1:6379"`
	Username string `json:",optional"`
	Password string `json:",optional"`
	DB       int    `json:",default=0"`
}

// NewRedis 构造 go-redis/v9 client，构造期 PING 验证连通性，失败返回 error（fail-fast）
func NewRedis(c RedisConf) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     c.Addr,
		Username: c.Username,
		Password: c.Password,
		DB:       c.DB,
	})
	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, fmt.Errorf("redis ping %s: %w", c.Addr, err)
	}
	return client, nil
}
