package main

import (
	"flag"
	"fmt"
	"os"

	"base-admin/modules"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/config"
)

func main() {
	cfgPath := flag.String("config", "config/config.yaml", "配置文件路径")
	checkOnly := flag.Bool("check", false, "仅执行启动只读自检（表/权限码/租户一致性）后退出")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		os.Exit(1)
	}

	app, err := boot.New(cfg, modules.All())
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化底座失败: %v\n", err)
		os.Exit(1)
	}

	if *checkOnly {
		if err := app.CheckOnly(); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(1)
		}
		fmt.Println("启动自检全部通过")
		return
	}

	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "服务异常退出: %v\n", err)
		os.Exit(1)
	}
}
