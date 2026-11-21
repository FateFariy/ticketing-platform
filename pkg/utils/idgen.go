// Package utils 提供通用工具：雪花 ID，以及切片/字符串/分页等辅助函数
package utils

import (
	"github.com/bwmarrin/snowflake"
)

// Node 雪花节点：节点号 1 在 NewNode 合法域内，构造必然成功
// 多实例部署时须为每个进程分配不同节点号。
var Node, _ = snowflake.NewNode(1)

// GetSnowflakeNextID 生成雪花 ID
func GetSnowflakeNextID() int64 {
	return Node.Generate().Int64()
}
