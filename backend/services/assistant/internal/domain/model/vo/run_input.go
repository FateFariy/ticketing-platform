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

// ProgramRef 历史轮次中展示过的节目卡片引用，仅含 ID 与标题，用于模型指代消解
type ProgramRef struct {
	ProgramId string `json:"programId"` // 节目 ID 十进制字符串
	Title     string `json:"title"`
}

// MessagePair 一轮历史问答
type MessagePair struct {
	User        string        `json:"user"`
	Assistant   string        `json:"assistant"`   // 剥离卡标记后的干净回答文本
	CreatedAt   string        `json:"createdAt"`   // 轮次创建时间，UTC+8 YYYY-MM-DD HH:mm:ss
	ProgramRefs []*ProgramRef `json:"programRefs"` // 本轮展示的节目卡片引用，空切片表示无数据
}
