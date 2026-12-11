package channel

import (
	adapter "github.com/swiftbit/ticketing-platform/services/pay/internal/domain/adapter"
	errorx "github.com/swiftbit/ticketing-platform/services/pay/internal/error"
)

// PayChannelFactoryImpl 基于 map 的渠道工厂，按 channel 字符串路由到已注册的 PayChannel 实现
type PayChannelFactoryImpl struct {
	channels map[string]adapter.PayChannel
}

var _ adapter.PayChannelFactory = (*PayChannelFactoryImpl)(nil)

// NewPayChannelFactory 构造一个空的渠道工厂
func NewPayChannelFactory() *PayChannelFactoryImpl {
	return &PayChannelFactoryImpl{
		channels: make(map[string]adapter.PayChannel),
	}
}

// Register 注册一个渠道实现
func (f *PayChannelFactoryImpl) Register(channel string, ch adapter.PayChannel) {
	f.channels[channel] = ch
}

// Get 根据渠道标识返回对应的 PayChannel 实现；未注册的渠道返回 ErrChannelNotSupported
func (f *PayChannelFactoryImpl) Get(channel string) (adapter.PayChannel, error) {
	ch, ok := f.channels[channel]
	if !ok {
		return nil, errorx.ErrChannelNotSupported
	}
	return ch, nil
}
