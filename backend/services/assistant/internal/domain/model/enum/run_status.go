package enum

// RunStatus 轮次状态：running → finished / error / cancelled，终态不可回退
type RunStatus string

const (
	RunStatusRunning   RunStatus = "running"   // 运行中
	RunStatusFinished  RunStatus = "finished"  // 正常结束
	RunStatusError     RunStatus = "error"     // 异常结束
	RunStatusCancelled RunStatus = "cancelled" // 被取消
)

// IsTerminal 判断轮次是否已进入终态
func (r RunStatus) IsTerminal() bool {
	switch r {
	case RunStatusFinished, RunStatusError, RunStatusCancelled:
		return true
	default:
		return false
	}
}
