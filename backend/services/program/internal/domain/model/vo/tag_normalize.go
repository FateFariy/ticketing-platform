package vo

import "github.com/swiftbit/ticketing-platform/services/program/internal/domain/model/enum"

// TagNormalizeItem 单维度待归一取值
type TagNormalizeItem struct {
	Dimension enum.TagDimension // 标签维度
	Values    []string          // 同维度待归一取值
}

// TagNormalizeItemResult 单维度归一结果，Err 非空表示该维度归一失败
type TagNormalizeItemResult struct {
	Dimension  enum.TagDimension // 标签维度
	Candidates [][]string        // 与同组 Values 等长的候选列表
	Err        string            // 该维度归一失败的错误文本
}
