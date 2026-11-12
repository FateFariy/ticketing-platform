package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	svcconfig "github.com/swiftbit/ticketing-platform/services/assistant/internal/config"
)

func main() {
	var cfg svcconfig.Config
	// -f 覆盖默认路径；YAML 非法或缺失时 LoadConfig 直接终止进程。
	pkgconfig.LoadConfig(&cfg, "etc/assistant.yaml")

	server, closeFn, err := Build(cfg)
	if err != nil {
		logx.Errorf("[assistant] bootstrap failed: %v", err)
		fmt.Fprintln(os.Stderr, "bootstrap failed:", err)
		os.Exit(1)
	}

	logx.Infof("[assistant] listening on %s:%d", cfg.Http.Host, cfg.Http.Port)

	done := make(chan struct{})
	go func() {
		defer close(done)
		server.Start()
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	select {
	case sig := <-quit:
		logx.Infof("[assistant] 收到信号 %s，开始优雅退出", sig)
	case <-done:
	}

	if err := closeFn(); err != nil {
		logx.Errorf("[assistant] 优雅退出失败: %v", err)
		os.Exit(1)
	}
}
