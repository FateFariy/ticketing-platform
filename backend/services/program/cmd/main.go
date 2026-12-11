package main

import (
	"fmt"
	"os"

	pkgconfig "github.com/swiftbit/ticketing-platform/pkg/config"
	"github.com/swiftbit/ticketing-platform/pkg/logx"
	svcconfig "github.com/swiftbit/ticketing-platform/services/program/internal/config"
)

func main() {
	var cfg svcconfig.Config
	// -f 覆盖默认路径；YAML 非法或缺失时 LoadConfig 直接终止进程
	pkgconfig.LoadConfig(&cfg, "etc/program.yaml")

	server, err := Build(&cfg)
	if err != nil {
		logx.Errorf("[program] bootstrap failed: %v", err)
		fmt.Fprintln(os.Stderr, "bootstrap failed:", err)
		os.Exit(1)
	}

	logx.Infof("[program] starting...")
	server.Start()
}
