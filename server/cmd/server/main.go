package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"base-admin/modules"
	"base-admin/pkg/appkit/boot"
	"base-admin/pkg/appkit/config"

	"github.com/gin-gonic/gin"
)

func main() {
	cfgPath := flag.String("config", "config/config.yaml", "配置文件路径")
	checkOnly := flag.Bool("check", false, "仅执行启动只读自检（表/权限码/租户一致性）后退出")
	dump := flag.Bool("dump", false, "输出模块、扩展点与配置段清单（JSON，只读）后退出")
	flag.Parse()

	if *dump {
		// 保持 stdout 为纯 JSON，屏蔽 gin 的模式提示等调试输出
		gin.DefaultWriter = io.Discard
	}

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

	if *dump {
		if err := app.Dump(os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "输出模块清单失败: %v\n", err)
			os.Exit(1)
		}
		return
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
