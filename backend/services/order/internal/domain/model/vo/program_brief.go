package vo

// CategoryBrief 票档展示摘要
type CategoryBrief struct {
	TicketCategoryId int64  `json:"ticketCategoryId"` // 票档 ID
	Name             string `json:"name"`             // 票档名
}

// ProgramBrief 节目展示摘要
type ProgramBrief struct {
	ProgramId  int64            `json:"programId"`  // 节目 ID
	Title      string           `json:"title"`      // 节目标题
	ImageUrl   string           `json:"imageUrl"`   // 节目图片地址
	Venue      string           `json:"venue"`      // 场馆
	City       string           `json:"city"`       // 城市
	ShowTime   string           `json:"showTime"`   // 演出时间（UTC+8 字符串）
	Categories []*CategoryBrief `json:"categories"` // 票档摘要
}
