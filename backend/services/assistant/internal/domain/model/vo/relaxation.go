package vo

// 放宽结果状态取值
const (
	RelaxOutcomeMet                  = "met"                    // 达到阈值
	RelaxOutcomeExhausted            = "exhausted"              // 可用步骤执行完仍不足
	RelaxOutcomeNoRelaxableDimension = "no_relaxable_dimension" // 低于阈值但没有可用维度
)

// RelaxStep 单个放宽步骤：记录维度、前后通过数与放宽后的实际取值
type RelaxStep struct {
	Dim      string   `json:"dim"`                // date_window | genre_preference | hot_cities
	Before   int      `json:"before"`             // 本步执行前可见节目数
	After    int      `json:"after"`              // 本步执行后可见节目数
	DateFrom string   `json:"dateFrom,omitempty"` // 放宽后的起始时间，仅 date_window
	DateTo   string   `json:"dateTo,omitempty"`   // 放宽后的截止时间，仅 date_window
	Cities   []string `json:"cities,omitempty"`   // 放宽后参与检索的城市，仅 hot_cities，原城市在前
}

// Relaxation 本轮供给调节结果：模型视图与 tool.result 序列化同一份事实
type Relaxation struct {
	Threshold int          `json:"threshold"` // 本轮阈值
	Outcome   string       `json:"outcome"`   // met | exhausted | no_relaxable_dimension
	Steps     []*RelaxStep `json:"steps"`     // 按执行顺序排列，未放宽时为空数组
}
