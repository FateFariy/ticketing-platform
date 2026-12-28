package enum

// PreferencePolarity 记忆偏好的极性，投影为标签时 prefer→include、avoid→exclude
type PreferencePolarity string

const (
	PreferencePolarityPrefer PreferencePolarity = "prefer" // 偏好
	PreferencePolarityAvoid  PreferencePolarity = "avoid"  // 排除
)

// IsAvoid 判断极性是否为避免
func (p PreferencePolarity) IsAvoid() bool {
	return p == PreferencePolarityAvoid
}
