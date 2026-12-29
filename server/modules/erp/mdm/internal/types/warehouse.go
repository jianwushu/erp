package types

import "github.com/google/uuid"

// ============================================================================
// 入参（Query / Req）
// ============================================================================

type SaveWarehouseReq struct {
	WhCode         string     `json:"whCode" binding:"required"`
	WhName         string     `json:"whName" binding:"required"`
	WhType         string     `json:"whType"`
	ManagerID      *uuid.UUID `json:"managerId"`
	Address        string     `json:"address"`
	AllowNegative  bool       `json:"allowNegative"`
	EnableLocation bool       `json:"enableLocation"`
	Status         string     `json:"status"`
	Remark         string     `json:"remark"`
}

type SaveLocationReq struct {
	WarehouseID uuid.UUID `json:"warehouseId" binding:"required"`
	LocCode     string    `json:"locCode" binding:"required"`
	LocName     string    `json:"locName" binding:"required"`
	Zone        string    `json:"zone"`
	Status      string    `json:"status"`
	Remark      string    `json:"remark"`
}

type SaveRoleWarehouseReq struct {
	AllWarehouse bool        `json:"allWarehouse"`
	WarehouseIDs []uuid.UUID `json:"warehouseIds"`
}

// ============================================================================
// 出参（Resp / DTO）
// ============================================================================

type RoleWarehouseResp struct {
	RoleID       uuid.UUID   `json:"roleId"`
	RoleCode     string      `json:"roleCode"`
	RoleName     string      `json:"roleName"`
	AllWarehouse bool        `json:"allWarehouse"`
	WarehouseIDs []uuid.UUID `json:"warehouseIds"`
}
