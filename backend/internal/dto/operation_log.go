package dto

import "time"

type OperationLogQuery struct {
	Page     int        `form:"page,default=1" binding:"min=1,max=10000000"`
	PerPage  int        `form:"per_page,default=20" binding:"min=1,max=100"`
	From     *time.Time `form:"from"`
	To       *time.Time `form:"to"`
	Module   string     `form:"module" binding:"max=128"`
	Action   string     `form:"action" binding:"max=64"`
	Operator string     `form:"operator" binding:"max=64"`
	Result   string     `form:"result" binding:"omitempty,oneof=success failed partial"`
	Keyword  string     `form:"keyword" binding:"max=128"`
}

type OperationLogItem struct {
	ID         uint64    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	OperatorID *uint64   `json:"operator_id,omitempty"`
	Operator   string    `json:"operator"`
	Module     string    `json:"module"`
	Action     string    `json:"action"`
	TargetID   *uint64   `json:"target_id,omitempty"`
	Object     string    `json:"object"`
	Result     string    `json:"result"`
	IP         string    `json:"ip"`
	Client     string    `json:"client"`
}
