package vo

// ProgramBrief 节目展示摘要
type ProgramBrief struct {
	ProgramId int64  `json:"programId"` // 节目 ID
	Title     string `json:"title"`     // 节目标题
	ImageUrl  string `json:"imageUrl"`  // 节目图片地址
	Venue     string `json:"venue"`     // 场馆
	City      string `json:"city"`      // 城市
	ShowTime  string `json:"showTime"`  // 演出时间（UTC+8 字符串）
}
