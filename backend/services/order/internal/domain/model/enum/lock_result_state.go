package enum

// LockResultState 锁座结果回查三态，对应 program 侧锁座结果
type LockResultState int8

const (
	LockResultStatePending LockResultState = 1 // 结果未定，锁座在途
	LockResultStateLocked  LockResultState = 2 // 锁定成功，携带座位明细
	LockResultStateFailed  LockResultState = 3 // 锁座已确定失败
)
