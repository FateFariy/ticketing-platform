// Package grpc 实现 program 服务的 gRPC handler（骨架占位）
package grpc

import (
	pb "github.com/swiftbit/ticketing-platform/pkg/grpc/gen/program"
)

// ProgramRpcServer 骨架占位：仅嵌入 UnimplementedProgramServer，业务方法待补齐
type ProgramRpcServer struct {
	pb.UnimplementedProgramServer
}

var _ pb.ProgramServer = (*ProgramRpcServer)(nil)

// NewProgramRpcServer 构造 gRPC handler（骨架占位）
func NewProgramRpcServer() *ProgramRpcServer {
	return &ProgramRpcServer{}
}
