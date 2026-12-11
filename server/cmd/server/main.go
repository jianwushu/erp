package main

import (
	"flag"
	"log"

	"github.com/erp-base/appkit/boot"
	"github.com/erp-base/appkit/config"
	"github.com/erp-base/erp-server/internal/modules/scm"
	"github.com/erp-base/erp-server/internal/modules/sys"
)

func main() {
	cfgPath := flag.String("config", "config/config.yaml", "path to yaml config file")
	flag.Parse()

	cfg, err := config.Load[config.BaseConfig](*cfgPath, "ERP")
	if err != nil {
		log.Fatalf("load config failed: %v", err)
	}

	app, err := boot.NewApp(*cfg)
	if err != nil {
		log.Fatalf("init appkit failed: %v", err)
	}

	// 1. 装配平台与租户系统模块（并向底座注入租户解析器与 RBAC 范围加载器）
	sysSvc := sys.NewService(app.Tx, app.JWT)
	app.SetTenantMetaResolver(sysSvc)
	app.SetScopeLoader(sysSvc)
	sysMod := sys.NewModule(sysSvc, app.AuthzReg)

	// 2. 装配供应链一体化模块（master / inventory / purchase / sales / production / report）
	scmMod := scm.NewModule(app.Tx, app.CodeGen, app.Approval, app.EventBus, app.AuthzReg)

	app.RegisterModules(sysMod, scmMod)

	if err := app.Run(); err != nil {
		log.Fatalf("server exited with error: %v", err)
	}
}
