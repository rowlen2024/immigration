package dto

// PageProjectListRequest 后台新闻的已关联项目或可选项目，始终分页。
type PageProjectListRequest struct {
	Page    int    `form:"page,default=1" binding:"min=1"`
	PerPage int    `form:"per_page,default=20" binding:"min=1,max=100"`
	Linked  bool   `form:"linked,default=true"`
	Name    string `form:"name"`
}

type AddPageProjectsRequest struct {
	ProjectIDs []uint64 `json:"project_ids" binding:"required,min=1,dive,gt=0"`
}

type AdminPageProject struct {
	ProjectOption
	Status int8 `json:"status"`
}
