package vo

// AppliedSpec 生效规格的边界表示：时间与金额一律字符串，用于事件回传与基线缓存
type AppliedSpec struct {
	Spec      AppliedSearchSpec `json:"spec"`      // 生效条件
	UpdatedAt string            `json:"updatedAt"` // YYYY-MM-DD HH:mm:ss，UTC+8
}

// AppliedSearchSpec 生效条件的边界字段，时间与金额均为字符串
type AppliedSearchSpec struct {
	Query    string         `json:"query,omitempty"`    // 自由文本检索词
	City     string         `json:"city,omitempty"`     // 城市
	Tags     []TagCondition `json:"tags"`               // nil 未指定，[] 明确不限
	DateFrom string         `json:"dateFrom,omitempty"` // YYYY-MM-DD HH:mm:ss，UTC+8
	DateTo   string         `json:"dateTo,omitempty"`   // YYYY-MM-DD HH:mm:ss，UTC+8
	PriceMax string         `json:"priceMax,omitempty"` // 元，十进制字符串
}
