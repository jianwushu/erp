package model

import (
	"time"

	"base-admin/pkg/appkit/pgdb"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// WfInstance 流程实例表（含草稿与发起时冻结的流程/表单快照）。
type WfInstance struct {
	pgdb.BaseModel
	InstNo            string         `gorm:"type:varchar(64);not null" json:"instNo"`
	DefID             uuid.UUID      `gorm:"type:uuid;not null" json:"defId"`
	DefCode           string         `gorm:"type:varchar(64);not null" json:"defCode"`
	DefName           string         `gorm:"type:varchar(128);not null;default:''" json:"defName"`
	DefVersion        int            `gorm:"not null;default:1" json:"defVersion"`
	BizType           string         `gorm:"type:varchar(64);not null;default:''" json:"bizType"`
	BizID             *uuid.UUID     `gorm:"type:uuid" json:"bizId,omitempty"`
	Title             string         `gorm:"type:varchar(200);not null;default:''" json:"title"`
	Summary           string         `gorm:"type:varchar(500);not null;default:''" json:"summary"`
	FlowSnapshot      FlowTree       `gorm:"type:jsonb;not null;default:'{}'" json:"flowSnapshot"`
	FormSnapshot      FormSchema     `gorm:"type:jsonb;not null;default:'[]'" json:"formSnapshot"`
	FormData          JSONMap        `gorm:"type:jsonb;not null;default:'{}'" json:"formData"`
	SelfAssignees     SelfAssignees  `gorm:"type:jsonb;not null;default:'{}'" json:"selfAssignees"`
	ActiveBranches    ActiveBranches `gorm:"type:jsonb;not null;default:'[]'" json:"activeBranches"`
	InitiatorID       uuid.UUID      `gorm:"type:uuid;not null" json:"initiatorId"`
	InitiatorName     string         `gorm:"type:varchar(64);not null;default:''" json:"initiatorName"`
	InitiatorDeptID   *uuid.UUID     `gorm:"type:uuid" json:"initiatorDeptId,omitempty"`
	InitiatorDeptName string         `gorm:"type:varchar(64);not null;default:''" json:"initiatorDeptName"`
	Status            string         `gorm:"type:varchar(16);not null;default:'running'" json:"status"`
	CurrentNodeNames  string         `gorm:"type:varchar(512);not null;default:''" json:"currentNodeNames"`
	InitiatorDeleted  bool           `gorm:"not null;default:false" json:"initiatorDeleted"`
	StartedAt         *time.Time     `json:"startedAt,omitempty"`
	FinishedAt        *time.Time     `json:"finishedAt,omitempty"`
	DurationSec       int64          `gorm:"not null;default:0" json:"durationSec"`
	LockVersion       int            `gorm:"not null;default:1" json:"lockVersion"`
}

func (WfInstance) TableName() string { return "wf_instance" }

// WfTask 审批任务表（待办 / 已办 / 加签子任务）。
type WfTask struct {
	ID                   uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	InstanceID           uuid.UUID  `gorm:"type:uuid;not null" json:"instanceId"`
	BranchPath           string     `gorm:"type:varchar(128);not null;default:'root'" json:"branchPath"`
	NodeID               string     `gorm:"type:varchar(64);not null" json:"nodeId"`
	NodeName             string     `gorm:"type:varchar(128);not null" json:"nodeName"`
	NodePreset           string     `gorm:"type:varchar(64);not null;default:''" json:"nodePreset"`
	TaskType             string     `gorm:"type:varchar(16);not null;default:'approve'" json:"taskType"`
	ApproveMode          string     `gorm:"type:varchar(16);not null;default:'any'" json:"approveMode"`
	ApprovePercent       int        `gorm:"not null;default:0" json:"approvePercent"`
	SeqOrder             int        `gorm:"not null;default:0" json:"seqOrder"`
	ParentTaskID         *uuid.UUID `gorm:"type:uuid" json:"parentTaskId,omitempty"`
	AddSignType          string     `gorm:"type:varchar(16);not null;default:''" json:"addSignType"`
	AssigneeID           uuid.UUID  `gorm:"type:uuid;not null" json:"assigneeId"`
	AssigneeName         string     `gorm:"type:varchar(64);not null;default:''" json:"assigneeName"`
	OriginalAssigneeID   *uuid.UUID `gorm:"type:uuid" json:"originalAssigneeId,omitempty"`
	OriginalAssigneeName string     `gorm:"type:varchar(64);not null;default:''" json:"originalAssigneeName"`
	Status               string     `gorm:"type:varchar(16);not null;default:'pending'" json:"status"`
	Comment              string     `gorm:"type:varchar(1000);not null;default:''" json:"comment"`
	DueAt                *time.Time `json:"dueAt,omitempty"`
	RemindCount          int        `gorm:"not null;default:0" json:"remindCount"`
	HandledAt            *time.Time `json:"handledAt,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
	UpdatedAt            time.Time  `json:"updatedAt"`
}

func (WfTask) TableName() string { return "wf_task" }

func (t *WfTask) BeforeCreate(_ *gorm.DB) error {
	if t.ID == uuid.Nil {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		t.ID = id
	}
	return nil
}

// WfHistory 审批流转记录表（只追加审计轨迹）。
type WfHistory struct {
	ID           uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	InstanceID   uuid.UUID       `gorm:"type:uuid;not null" json:"instanceId"`
	TaskID       *uuid.UUID      `gorm:"type:uuid" json:"taskId,omitempty"`
	NodeID       string          `gorm:"type:varchar(64);not null;default:''" json:"nodeId"`
	NodeName     string          `gorm:"type:varchar(128);not null;default:''" json:"nodeName"`
	Action       string          `gorm:"type:varchar(32);not null" json:"action"`
	OperatorID   *uuid.UUID      `gorm:"type:uuid" json:"operatorId,omitempty"`
	OperatorName string          `gorm:"type:varchar(64);not null;default:''" json:"operatorName"`
	Comment      string          `gorm:"type:varchar(1000);not null;default:''" json:"comment"`
	TargetInfo   string          `gorm:"type:varchar(256);not null;default:''" json:"targetInfo"`
	Attachments  AttachmentsJSON `gorm:"type:jsonb;not null;default:'[]'" json:"attachments"`
	DurationSec  int64           `gorm:"not null;default:0" json:"durationSec"`
	CreatedAt    time.Time       `json:"createdAt"`
}

func (WfHistory) TableName() string { return "wf_history" }

func (h *WfHistory) BeforeCreate(_ *gorm.DB) error {
	if h.ID == uuid.Nil {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		h.ID = id
	}
	return nil
}

// WfCC 抄送记录表。
type WfCC struct {
	ID         uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	InstanceID uuid.UUID  `gorm:"type:uuid;not null" json:"instanceId"`
	NodeID     string     `gorm:"type:varchar(64);not null;default:''" json:"nodeId"`
	NodeName   string     `gorm:"type:varchar(128);not null;default:''" json:"nodeName"`
	UserID     uuid.UUID  `gorm:"type:uuid;not null" json:"userId"`
	UserName   string     `gorm:"type:varchar(64);not null;default:''" json:"userName"`
	IsRead     bool       `gorm:"not null;default:false" json:"isRead"`
	ReadAt     *time.Time `json:"readAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

func (WfCC) TableName() string { return "wf_cc" }

func (c *WfCC) BeforeCreate(_ *gorm.DB) error {
	if c.ID == uuid.Nil {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		c.ID = id
	}
	return nil
}

// WfDelegate 审批代理规则表。
type WfDelegate struct {
	pgdb.BaseModel
	DelegatorID   uuid.UUID `gorm:"type:uuid;not null" json:"delegatorId"`
	DelegatorName string    `gorm:"type:varchar(64);not null;default:''" json:"delegatorName"`
	DelegateeID   uuid.UUID `gorm:"type:uuid;not null" json:"delegateeId"`
	DelegateeName string    `gorm:"type:varchar(64);not null;default:''" json:"delegateeName"`
	DefCode       string    `gorm:"type:varchar(64);not null;default:''" json:"defCode"`
	StartAt       time.Time `gorm:"not null" json:"startAt"`
	EndAt         time.Time `gorm:"not null" json:"endAt"`
	Status        int16     `gorm:"not null;default:1" json:"status"`
	Remark        string    `gorm:"type:varchar(500);not null;default:''" json:"remark"`
}

func (WfDelegate) TableName() string { return "wf_delegate" }
