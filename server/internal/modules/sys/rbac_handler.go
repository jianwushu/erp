package sys

import (
	"github.com/erp-base/appkit/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (m *Module) registerRBACRoutes(sysGrp *gin.RouterGroup) {
	guard := httpx.RequirePerm(m.authzReg, "sys:rbac:manage")

	// 部门管理
	sysGrp.GET("/depts", guard, m.listDepts)
	sysGrp.POST("/depts", guard, m.createDept)
	sysGrp.PUT("/depts/:id", guard, m.updateDept)
	sysGrp.DELETE("/depts/:id", guard, m.deleteDept)

	// 用户管理（完整 CRUD + 角色绑定 + 重置密码）
	sysGrp.PUT("/users/:id", guard, m.updateUser)
	sysGrp.PUT("/users/:id/password", guard, m.resetUserPassword)
	sysGrp.DELETE("/users/:id", guard, m.deleteUser)

	// 角色管理（完整 CRUD + 菜单/部门/仓库权限分配）
	sysGrp.POST("/roles", guard, m.createRole)
	sysGrp.PUT("/roles/:id", guard, m.updateRole)
	sysGrp.DELETE("/roles/:id", guard, m.deleteRole)

	// 菜单与权限点管理
	sysGrp.GET("/menus", guard, m.listMenus)
	sysGrp.POST("/menus", guard, m.createMenu)
	sysGrp.PUT("/menus/:id", guard, m.updateMenu)
	sysGrp.DELETE("/menus/:id", guard, m.deleteMenu)
	sysGrp.POST("/menus/init-defaults", guard, m.initDefaultMenus)
}

func (m *Module) listDepts(c *gin.Context) {
	list, err := m.svc.ListDepts(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (m *Module) createDept(c *gin.Context) {
	var req SysDept
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("部门参数无效"))
		return
	}
	if err := m.svc.CreateDept(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (m *Module) updateDept(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效部门 ID"))
		return
	}
	var patch map[string]any
	if err := c.ShouldBindJSON(&patch); err != nil {
		httpx.Fail(c, httpx.BadRequest("部门参数无效"))
		return
	}
	delete(patch, "id")
	delete(patch, "tenant_id")
	if err := m.svc.UpdateDept(c.Request.Context(), id, patch); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) deleteDept(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效部门 ID"))
		return
	}
	if err := m.svc.DeleteDept(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) updateUser(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效用户 ID"))
		return
	}
	var req SaveUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("用户参数无效"))
		return
	}
	if err := m.svc.UpdateUserWithRoles(c.Request.Context(), id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) resetUserPassword(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效用户 ID"))
		return
	}
	var req struct {
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("请输入新密码"))
		return
	}
	if err := m.svc.ResetUserPassword(c.Request.Context(), id, req.Password); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) deleteUser(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效用户 ID"))
		return
	}
	if err := m.svc.DeleteUser(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) createRole(c *gin.Context) {
	var req SaveRoleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("角色参数无效"))
		return
	}
	r, err := m.svc.CreateRole(c.Request.Context(), req)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, r)
}

func (m *Module) updateRole(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效角色 ID"))
		return
	}
	var req SaveRoleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("角色参数无效"))
		return
	}
	if err := m.svc.UpdateRoleAndGrants(c.Request.Context(), id, req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) deleteRole(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效角色 ID"))
		return
	}
	if err := m.svc.DeleteRole(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) listMenus(c *gin.Context) {
	list, err := m.svc.ListMenus(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, list)
}

func (m *Module) createMenu(c *gin.Context) {
	var req SysMenu
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.BadRequest("菜单参数无效"))
		return
	}
	if err := m.svc.CreateMenu(c.Request.Context(), &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, req)
}

func (m *Module) updateMenu(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效菜单 ID"))
		return
	}
	var patch map[string]any
	if err := c.ShouldBindJSON(&patch); err != nil {
		httpx.Fail(c, httpx.BadRequest("菜单参数无效"))
		return
	}
	delete(patch, "id")
	delete(patch, "tenant_id")
	if err := m.svc.UpdateMenu(c.Request.Context(), id, patch); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) deleteMenu(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("无效菜单 ID"))
		return
	}
	if err := m.svc.DeleteMenu(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nil)
}

func (m *Module) initDefaultMenus(c *gin.Context) {
	cnt, err := m.svc.InitDefaultMenus(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, gin.H{"inserted": cnt})
}
