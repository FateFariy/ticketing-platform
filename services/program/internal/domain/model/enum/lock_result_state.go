package enum

// LockResultState 锁座结果三态，与 proto 的 LockResultState 语义一一对应
type LockResultState int32

const (
	LockResultStatePending LockResultState = 1 // 结果未定，锁座在途
	LockResultStateLocked  LockResultState = 2 // 锁定成功，携带座位明细
	LockResultStateFailed  LockResultState = 3 // 锁座已确定失败
)

// IsValid 判断是否为合法的三态取值
func (s LockResultState) IsValid() bool {
	switch s {
	case LockResultStatePending, LockResultStateLocked, LockResultStateFailed:
		return true
	default:
		return false
	}
}
