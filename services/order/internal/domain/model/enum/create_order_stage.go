package enum

// CreateOrderStage 创建订单消息阶段
type CreateOrderStage string

const (
	CreateOrderStagePending CreateOrderStage = "pending" // 锁座前受理
	CreateOrderStageReady   CreateOrderStage = "ready"   // 锁座成功可落库
)
