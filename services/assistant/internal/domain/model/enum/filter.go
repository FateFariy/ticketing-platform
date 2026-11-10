package enum

// FilterReason 硬约束过滤的原因码，用于 rankReasons 与前端展示
type FilterReason string

const (
	FilterReasonNotOnSale                 FilterReason = "not_on_sale"                  // 未开售
	FilterReasonSoldOut                   FilterReason = "sold_out"                     // 已售罄
	FilterReasonInsufficientRemain        FilterReason = "insufficient_remain"          // 余量不足
	FilterReasonPurchaseLimitExceeded     FilterReason = "purchase_limit_exceeded"      // 超出限购
	FilterReasonShowtimeMismatch          FilterReason = "showtime_mismatch"            // 场次时间不符
	FilterReasonCityMismatch              FilterReason = "city_mismatch"                // 城市不符
	FilterReasonTagExcludedByConversation FilterReason = "tag_excluded_by_conversation" // 被对话标签排除
	FilterReasonTagExcludedByMemory       FilterReason = "tag_excluded_by_memory"       // 被记忆标签排除
	FilterReasonOverPriceCap              FilterReason = "over_price_cap"               // 超过价格上限
)
