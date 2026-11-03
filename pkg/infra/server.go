// Package infra 仓库根共享的基础设施构造层
// 只暴露构造函数，不暴露全局变量；每个构造函数失败即返回 error（Must 构造为 panic）
//
// 文件分工：server.go 聚合与 HTTP/gRPC 入站、grpc.go 出站客户端、
// redis.go Redis 客户端、mysql.go GORM 连接、tx_manager.go 事务、shard_manager.go 分片占位
//
// HTTP 侧：go-zero rest.Server（配置 + middleware 生态）
// gRPC 侧：go-zero zrpc.RpcServer（直连模式，不依赖 Etcd）
package infra

import (
	"io"
	"net/http"
	"sync"

	"github.com/zeromicro/go-zero/core/proc"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

// LifecycleComponent 可由 Server 统一启停的组件（消费者、周期任务等）
type LifecycleComponent interface {
	Start()
	Stop()
}

// closerComponent 把 io.Closer 适配成 LifecycleComponent，Stop 幂等
type closerComponent struct {
	once sync.Once
	c    io.Closer
}

func (c *closerComponent) Start() {}

func (c *closerComponent) Stop() { c.once.Do(func() { _ = c.c.Close() }) }

// CloserComponent 把 io.Closer 包装成 LifecycleComponent，供 Server 组件列表使用
// 返回 nil 若 c 为 nil
func CloserComponent(c io.Closer) LifecycleComponent {
	if c == nil {
		return nil
	}
	return &closerComponent{c: c}
}

// Server 聚合 HTTP Server、gRPC Server 与可启停组件三者均可为 nil（纯 HTTP 或纯 gRPC）
type Server struct {
	HTTP *rest.Server
	RPC  *zrpc.RpcServer

	components []LifecycleComponent
	stopOnce   sync.Once
}

// NewServer 构造聚合 Server rest.Server / zrpc.RpcServer 中可给 nil
func NewServer(httpSrv *rest.Server, rpcSrv *zrpc.RpcServer, components ...LifecycleComponent) *Server {
	s := &Server{HTTP: httpSrv, RPC: rpcSrv}
	for _, c := range components {
		if c != nil {
			s.components = append(s.components, c)
		}
	}
	return s
}

// Start 注册关停监听后启动组件、gRPC，最后阻塞于 HTTP
// 纯 gRPC 场景阻塞等待 proc 关停信号
func (s *Server) Start() {
	// 组件按传入顺序启动，关停按相反顺序执行：后启动的先停
	for _, c := range s.components {
		c.Start()
	}
	for i := len(s.components) - 1; i >= 0; i-- {
		component := s.components[i]
		proc.AddShutdownListener(func() { component.Stop() })
	}

	if s.RPC != nil {
		go s.RPC.Start()
	}

	if s.HTTP != nil {
		s.HTTP.Start() // 阻塞
		return
	}

	done := make(chan struct{})
	proc.AddShutdownListener(func() { close(done) })
	<-done
}

// Stop 优雅关闭：组件逆序 Stop、HTTP Stop、gRPC Stop可重复调用
func (s *Server) Stop() {
	s.stopOnce.Do(func() {
		for i := len(s.components) - 1; i >= 0; i-- {
			s.components[i].Stop()
		}
		if s.HTTP != nil {
			s.HTTP.Stop()
		}
		if s.RPC != nil {
			s.RPC.Stop()
		}
	})
}

// NewHTTPServer 构造 go-zero rest.Server，内置统一 CORS，路由在构造内注册
func NewHTTPServer(c rest.RestConf, register func(*rest.Server)) *rest.Server {
	opts := []rest.RunOption{
		rest.WithCorsHeaders("*"),
		rest.WithCustomCors(func(header http.Header) {
			header.Add("Access-Control-Allow-Headers", "Content-Type,AccessToken,X-CSRF-Token,Authorization,Token,X-Token,X-User-Id,OS,Platform, Version")
			header.Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS,PATCH")
			header.Set("Access-Control-Expose-Headers", "Content-Length, Content-Type")
		}, nil, "*"),
	}

	srv := rest.MustNewServer(c, opts...)
	register(srv)
	return srv
}

// NewRPCServer 构造 go-zero zrpc Server（直连模式，不含 Etcd 配置）
// setup 里注册业务服务；dev/test 模式下额外注册 gRPC reflection 便于 grpcurl 调试
func NewRPCServer(c zrpc.RpcServerConf, setup func(*grpc.Server)) *zrpc.RpcServer {
	return zrpc.MustNewServer(c, func(gs *grpc.Server) {
		if setup != nil {
			setup(gs)
		}
		if c.Mode == "dev" || c.Mode == "test" {
			reflection.Register(gs)
		}
	})
}
