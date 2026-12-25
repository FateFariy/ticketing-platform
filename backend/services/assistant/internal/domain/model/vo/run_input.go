package vo

// RunInput 单轮生成的模型入参
type RunInput struct {
	History            []*MessagePair `json:"history"`
	MemoryBlock        string         `json:"memoryBlock"`
	WorkingMemoryBlock string         `json:"workingMemoryBlock"` // 本轮开始前加载的工作记忆格式化块，仅作参考注入
	Message            string         `json:"message"`
}

// RunResult 单轮生成结果
type RunResult struct {
	FinalText string `json:"finalText"`
	Steps     int32  `json:"steps"`
}

// MessagePair 一轮历史问答
type MessagePair struct {
	User      string `json:"user"`
	Assistant string `json:"assistant"`
	CreatedAt string `json:"createdAt"` // 轮次创建时间，UTC+8 YYYY-MM-DD HH:mm:ss
}
