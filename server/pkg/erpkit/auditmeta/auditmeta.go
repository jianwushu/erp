package auditmeta

import (
	"context"
	"strings"
	"time"

	"base-admin/pkg/appkit/pgdb"
	"base-admin/pkg/appkit/tenant"
	"github.com/google/uuid"
)

// Names 仅包含解析后的操作人与部门展示名称，可安全嵌入任意已含时间字段的单据 DTO（零字段冲突）。
type Names struct {
	DeptName       string `json:"deptName,omitempty"`
	CreatedByName  string `json:"createdByName,omitempty"`
	UpdatedByName  string `json:"updatedByName,omitempty"`
	ApprovedByName string `json:"approvedByName,omitempty"`
}

// ResolveNames 批量解析单据的创建人、修改人、审核人与所属部门名称（无 deptID 时回退取创建人部门）。
func ResolveNames(ctx context.Context, deptID, createdBy, updatedBy, approvedBy *uuid.UUID) Names {
	m := Resolve(ctx, Input{
		DeptID:     deptID,
		CreatedBy:  createdBy,
		UpdatedBy:  updatedBy,
		ApprovedBy: approvedBy,
	})
	return Names{
		DeptName:       m.DeptName,
		CreatedByName:  m.CreatedByName,
		UpdatedByName:  m.UpdatedByName,
		ApprovedByName: m.ApprovedByName,
	}
}

// Meta 统一单据审计与操作人展示字段（嵌入各业务单据 Detail/View DTO）。
type Meta struct {
	DeptID         *uuid.UUID `json:"deptId,omitempty"`
	DeptName       string     `json:"deptName,omitempty"`
	CreatedBy      *uuid.UUID `json:"createdBy,omitempty"`
	CreatedByName  string     `json:"createdByName,omitempty"`
	UpdatedBy      *uuid.UUID `json:"updatedBy,omitempty"`
	UpdatedByName  string     `json:"updatedByName,omitempty"`
	ApprovedBy     *uuid.UUID `json:"approvedBy,omitempty"`
	ApprovedByName string     `json:"approvedByName,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	ApprovedAt     *time.Time `json:"approvedAt,omitempty"`
}

// Input 构造单据审计展示信息所需的原始 ID 与时间戳。
type Input struct {
	DeptID     *uuid.UUID
	CreatedBy  *uuid.UUID
	UpdatedBy  *uuid.UUID
	ApprovedBy *uuid.UUID
	CreatedAt  time.Time
	UpdatedAt  time.Time
	ApprovedAt *time.Time
}

type userRow struct {
	ID       uuid.UUID  `gorm:"column:id"`
	Nickname string     `gorm:"column:nickname"`
	Username string     `gorm:"column:username"`
	DeptID   *uuid.UUID `gorm:"column:dept_id"`
}

type deptRow struct {
	ID   uuid.UUID `gorm:"column:id"`
	Name string    `gorm:"column:name"`
}

// Resolve 批量解析单个单据的创建人、修改人、审核人与所属部门名称。
// 若单据未显式记录 DeptID，则自动回退取创建人所属部门。
func Resolve(ctx context.Context, in Input) Meta {
	m := Meta{
		DeptID:     in.DeptID,
		CreatedBy:  in.CreatedBy,
		UpdatedBy:  in.UpdatedBy,
		ApprovedBy: in.ApprovedBy,
		CreatedAt:  in.CreatedAt,
		UpdatedAt:  in.UpdatedAt,
		ApprovedAt: in.ApprovedAt,
	}

	userIDs := make([]uuid.UUID, 0, 3)
	addUID := func(id *uuid.UUID) {
		if id == nil || *id == uuid.Nil {
			return
		}
		for _, exist := range userIDs {
			if exist == *id {
				return
			}
		}
		userIDs = append(userIDs, *id)
	}
	addUID(in.CreatedBy)
	addUID(in.UpdatedBy)
	addUID(in.ApprovedBy)

	db := pgdb.DB(ctx)
	userMap := make(map[uuid.UUID]userRow, len(userIDs))
	if len(userIDs) > 0 {
		var rows []userRow
		if err := db.Table("sys_user").
			Select("id, nickname, username, dept_id").
			Where("id IN ?", userIDs).
			Scan(&rows).Error; err == nil {
			for _, r := range rows {
				userMap[r.ID] = r
			}
		}
	}

	nameOf := func(id *uuid.UUID) string {
		if id == nil || *id == uuid.Nil {
			return ""
		}
		u, ok := userMap[*id]
		if !ok {
			return ""
		}
		if u.Nickname != "" {
			return u.Nickname
		}
		return u.Username
	}
	m.CreatedByName = nameOf(in.CreatedBy)
	m.UpdatedByName = nameOf(in.UpdatedBy)
	m.ApprovedByName = nameOf(in.ApprovedBy)

	deptID := in.DeptID
	if (deptID == nil || *deptID == uuid.Nil) && in.CreatedBy != nil {
		if u, ok := userMap[*in.CreatedBy]; ok && u.DeptID != nil && *u.DeptID != uuid.Nil {
			deptID = u.DeptID
			m.DeptID = deptID
		}
	}
	if deptID != nil && *deptID != uuid.Nil {
		var d deptRow
		if err := db.Table("sys_dept").
			Select("id, name").
			Where("id = ?", *deptID).
			Scan(&d).Error; err == nil {
			m.DeptName = d.Name
		}
	}
	return m
}

// UserOption 供业务单据需求人/采购员下拉及展示使用的最小用户摘要。
type UserOption struct {
	ID       uuid.UUID  `json:"id"`
	DeptID   *uuid.UUID `json:"deptId,omitempty"`
	DeptName string     `json:"deptName,omitempty"`
	Username string     `json:"username"`
	Nickname string     `json:"nickname"`
}

// DisplayName 返回用于展示的用户名称（优先昵称，回退账号）。
func (u UserOption) DisplayName() string {
	if u.Nickname != "" {
		return u.Nickname
	}
	return u.Username
}

// DeptOption 供业务单据需求部门下拉使用的最小部门摘要。
type DeptOption struct {
	ID       uuid.UUID  `json:"id"`
	ParentID *uuid.UUID `json:"parentId,omitempty"`
	Name     string     `json:"name"`
}

// OrgOptions 当前租户下启用中的部门与人员下拉集合。
type OrgOptions struct {
	Users []UserOption `json:"users"`
	Depts []DeptOption `json:"depts"`
}

// ListOrgOptions 查询当前租户启用中的部门与用户列表，供采购/业务表单选择需求部门与人员。
func ListOrgOptions(ctx context.Context) (OrgOptions, error) {
	db := pgdb.DB(ctx)
	var deptRows []struct {
		ID       uuid.UUID  `gorm:"column:id"`
		ParentID *uuid.UUID `gorm:"column:parent_id"`
		Name     string     `gorm:"column:name"`
	}
	if err := db.Table("sys_dept").
		Select("id, parent_id, name").
		Where("deleted_at IS NULL AND status = 1").
		Order("sort ASC, name ASC").
		Scan(&deptRows).Error; err != nil {
		return OrgOptions{}, err
	}
	deptNameMap := make(map[uuid.UUID]string, len(deptRows))
	depts := make([]DeptOption, 0, len(deptRows))
	for _, d := range deptRows {
		deptNameMap[d.ID] = d.Name
		depts = append(depts, DeptOption{
			ID:       d.ID,
			ParentID: d.ParentID,
			Name:     d.Name,
		})
	}

	var userRows []userRow
	if err := db.Table("sys_user").
		Select("id, nickname, username, dept_id").
		Where("deleted_at IS NULL AND status = 1").
		Order("nickname ASC, username ASC").
		Scan(&userRows).Error; err != nil {
		return OrgOptions{}, err
	}
	users := make([]UserOption, 0, len(userRows))
	for _, u := range userRows {
		opt := UserOption{
			ID:       u.ID,
			DeptID:   u.DeptID,
			Username: u.Username,
			Nickname: u.Nickname,
		}
		if u.DeptID != nil {
			opt.DeptName = deptNameMap[*u.DeptID]
		}
		users = append(users, opt)
	}
	return OrgOptions{Users: users, Depts: depts}, nil
}

// UserDeptID 查询指定用户的所属部门 ID（未查到或为空返回 nil）。
func UserDeptID(ctx context.Context, userID uuid.UUID) *uuid.UUID {
	if userID == uuid.Nil {
		return nil
	}
	var row struct {
		DeptID *uuid.UUID `gorm:"column:dept_id"`
	}
	if err := pgdb.DB(ctx).Table("sys_user").
		Select("dept_id").
		Where("id = ?", userID).
		Scan(&row).Error; err != nil {
		return nil
	}
	if row.DeptID == nil || *row.DeptID == uuid.Nil {
		return nil
	}
	return row.DeptID
}

// ResolveUserDeptMaps 批量解析用户摘要与部门名称映射（零 N+1 查询，供单据列表与详情使用）。
func ResolveUserDeptMaps(ctx context.Context, userIDs, deptIDs []uuid.UUID) (map[uuid.UUID]UserOption, map[uuid.UUID]string) {
	uMap := make(map[uuid.UUID]UserOption)
	dMap := make(map[uuid.UUID]string)
	db := pgdb.DB(ctx)

	uSet := make(map[uuid.UUID]struct{}, len(userIDs))
	uniqueUsers := make([]uuid.UUID, 0, len(userIDs))
	for _, id := range userIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := uSet[id]; !ok {
			uSet[id] = struct{}{}
			uniqueUsers = append(uniqueUsers, id)
		}
	}

	dSet := make(map[uuid.UUID]struct{}, len(deptIDs))
	uniqueDepts := make([]uuid.UUID, 0, len(deptIDs))
	addDept := func(id uuid.UUID) {
		if id == uuid.Nil {
			return
		}
		if _, ok := dSet[id]; !ok {
			dSet[id] = struct{}{}
			uniqueDepts = append(uniqueDepts, id)
		}
	}
	for _, id := range deptIDs {
		addDept(id)
	}

	if len(uniqueUsers) > 0 {
		var rows []userRow
		if err := db.Table("sys_user").
			Select("id, nickname, username, dept_id").
			Where("id IN ?", uniqueUsers).
			Scan(&rows).Error; err == nil {
			for _, r := range rows {
				uMap[r.ID] = UserOption{
					ID:       r.ID,
					DeptID:   r.DeptID,
					Username: r.Username,
					Nickname: r.Nickname,
				}
				if r.DeptID != nil {
					addDept(*r.DeptID)
				}
			}
		}
	}

	if len(uniqueDepts) > 0 {
		var rows []deptRow
		if err := db.Table("sys_dept").
			Select("id, name").
			Where("id IN ?", uniqueDepts).
			Scan(&rows).Error; err == nil {
			for _, r := range rows {
				dMap[r.ID] = r.Name
			}
		}
		for id, u := range uMap {
			if u.DeptID != nil {
				u.DeptName = dMap[*u.DeptID]
				uMap[id] = u
			}
		}
	}
	return uMap, dMap
}

// DeptAndDescendantIDs 查询指定部门及其所有子孙部门 ID（用于按部门过滤单据）。
func DeptAndDescendantIDs(ctx context.Context, deptID uuid.UUID) ([]uuid.UUID, error) {
	if deptID == uuid.Nil {
		return nil, nil
	}
	var ids []uuid.UUID
	err := pgdb.DB(ctx).Table("sys_dept").
		Select("id").
		Where("deleted_at IS NULL AND (id = ? OR ancestors @> ARRAY[?::uuid])", deptID, deptID).
		Pluck("id", &ids).Error
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		ids = []uuid.UUID{deptID}
	}
	return ids, nil
}

// SearchUserIDsByKeyword 按用户昵称或登录账号模糊搜索用户 ID（用于按需求人姓名/账号查询单据）。
func SearchUserIDsByKeyword(ctx context.Context, keyword string) ([]uuid.UUID, error) {
	like := "%" + keyword + "%"
	var ids []uuid.UUID
	err := pgdb.DB(ctx).Table("sys_user").
		Select("id").
		Where("deleted_at IS NULL AND (nickname ILIKE ? OR username ILIKE ?)", like, like).
		Pluck("id", &ids).Error
	return ids, err
}

// UserContact 用户展示名与联系电话。
type UserContact struct {
	Name  string
	Phone string
}

// ResolveUserContact 查询指定用户的展示名（优先昵称，回退账号）与联系电话。
func ResolveUserContact(ctx context.Context, userID *uuid.UUID) UserContact {
	if userID == nil || *userID == uuid.Nil {
		return UserContact{}
	}
	var row struct {
		Nickname string `gorm:"column:nickname"`
		Username string `gorm:"column:username"`
		Phone    string `gorm:"column:phone"`
	}
	if err := pgdb.DB(ctx).Table("sys_user").
		Select("nickname, username, phone").
		Where("id = ?", *userID).
		Scan(&row).Error; err != nil {
		return UserContact{}
	}
	name := strings.TrimSpace(row.Nickname)
	if name == "" {
		name = strings.TrimSpace(row.Username)
	}
	return UserContact{
		Name:  name,
		Phone: strings.TrimSpace(row.Phone),
	}
}

// OrgCompanyInfo 当前租户/组织的企业名称与默认联系信息。
type OrgCompanyInfo struct {
	CompanyName  string
	ContactName  string
	ContactPhone string
}

// ResolveOrgCompany 解析当前租户（优先）或顶级部门的企业名称、联系人与联系电话。
func ResolveOrgCompany(ctx context.Context) OrgCompanyInfo {
	var info OrgCompanyInfo
	db := pgdb.DB(ctx)

	if tid, ok := tenant.IDFromCtx(ctx); ok && tid != uuid.Nil {
		var tRow struct {
			Name         string `gorm:"column:name"`
			ContactName  string `gorm:"column:contact_name"`
			ContactPhone string `gorm:"column:contact_phone"`
		}
		if err := db.Table("sys_tenant").
			Select("name, contact_name, contact_phone").
			Where("id = ? AND deleted_at IS NULL", tid).
			Scan(&tRow).Error; err == nil {
			info.CompanyName = strings.TrimSpace(tRow.Name)
			info.ContactName = strings.TrimSpace(tRow.ContactName)
			info.ContactPhone = strings.TrimSpace(tRow.ContactPhone)
		}
	}

	if info.CompanyName == "" || info.ContactName == "" || info.ContactPhone == "" {
		var dRow struct {
			Name   string `gorm:"column:name"`
			Leader string `gorm:"column:leader"`
			Phone  string `gorm:"column:phone"`
		}
		if err := db.Table("sys_dept").
			Select("name, leader, phone").
			Where("parent_id IS NULL AND status = 1 AND deleted_at IS NULL").
			Order("sort ASC, created_at ASC").
			Limit(1).
			Scan(&dRow).Error; err == nil {
			if info.CompanyName == "" {
				info.CompanyName = strings.TrimSpace(dRow.Name)
			}
			if info.ContactName == "" {
				info.ContactName = strings.TrimSpace(dRow.Leader)
			}
			if info.ContactPhone == "" {
				info.ContactPhone = strings.TrimSpace(dRow.Phone)
			}
		}
	}
	return info
}
