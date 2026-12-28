package infra

import (
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// DialGrpc 构造出站 gRPC client 连接
func DialGrpc(addr string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
	if addr == "" {
		return nil, fmt.Errorf("gRPC addr 不能为空")
	}
	defaultOpts := []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	defaultOpts = append(defaultOpts, opts...)
	return grpc.NewClient(addr, defaultOpts...)
}
