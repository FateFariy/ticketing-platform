package vo

// RunInput 单轮生成的模型入参
type RunInput struct {
	SystemPrompt string         `json:"systemPrompt"`
	History      []*MessagePair `json:"history"`
	MemoryBlock  string         `json:"memoryBlock"`
	Message      string         `json:"message"`
	Tools        []string       `json:"tools"`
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
}
