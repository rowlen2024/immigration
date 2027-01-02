package model

import "time"

type OperationLog struct {
	ID         uint64        `gorm:"primaryKey;autoIncrement" json:"id"`
	OperatorID *uint64       `json:"operator_id"`
	Action     string        `gorm:"size:64;not null" json:"action"`
	Target     string        `gorm:"size:128;not null;default:''" json:"target"`
	TargetID   *uint64       `json:"target_id"`
	IP         string        `gorm:"size:45;not null;default:''" json:"ip"`
	Details    OperationInfo `gorm:"serializer:json;type:json" json:"-"`
	CreatedAt  time.Time     `json:"created_at"`
}

func (OperationLog) TableName() string { return "operation_logs" }

// OperationInfo 仅保留列表需要的快照。旧版网站设置的修订号和字段名不会被读取。
type OperationInfo struct {
	Operator string `json:"operator"`
	Object   string `json:"object"`
	Result   string `json:"result"`
	Client   string `json:"client"`
}
