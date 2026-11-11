// Package grpc 瀹炵幇 order 鏈嶅姟鐨?gRPC handler锛堥鏋跺崰浣嶏級
package grpc

import (
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/order"
)

// OrderRpcServer 楠ㄦ灦鍗犱綅锛氫粎宓屽叆 UnimplementedOrderServer锛屼笟鍔℃柟娉曞緟琛ラ綈
type OrderRpcServer struct {
	pb.UnimplementedOrderServer
}

var _ pb.OrderServer = (*OrderRpcServer)(nil)

// NewOrderRpcServer 鏋勯€?gRPC handler锛堥鏋跺崰浣嶏級
func NewOrderRpcServer() *OrderRpcServer {
	return &OrderRpcServer{}
}
