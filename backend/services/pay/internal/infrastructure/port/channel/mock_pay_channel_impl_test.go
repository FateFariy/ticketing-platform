package channel

import (
	"context"
	"net/http"
	"testing"
)

func TestMockPayChannelParseNotify(t *testing.T) {
	ch := NewMockPayChannel()

	tests := []struct {
		name        string
		body        string
		wantOrderNo int64
		wantErr     bool
	}{
		{name: "tradeNo 为订单号", body: `{"tradeNo":"123","amount":"19.90"}`, wantOrderNo: 123},
		{name: "tradeNo 带 mock 后缀", body: `{"tradeNo":"456_mock","amount":"19.90"}`, wantOrderNo: 456},
		{name: "缺少 amount", body: `{"tradeNo":"123_mock"}`, wantErr: true},
		{name: "tradeNo 非法", body: `{"tradeNo":"abc_mock","amount":"19.90"}`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, err := ch.ParseNotify(context.Background(), []byte(tt.body), http.Header{})
			if tt.wantErr {
				if err == nil {
					t.Fatalf("期望返回错误, 实际 event=%+v", event)
				}
				return
			}
			if err != nil {
				t.Fatalf("解析回调失败: %v", err)
			}
			if event.OrderNo != tt.wantOrderNo {
				t.Errorf("OrderNo = %d, 期望 %d", event.OrderNo, tt.wantOrderNo)
			}
		})
	}
}
