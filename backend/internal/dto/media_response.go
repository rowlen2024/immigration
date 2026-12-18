package dto

import "mygo-immigration/backend/internal/model"

// 上传时附带原图尺寸，富文本编辑器可直接写入宽高。未知尺寸时省略。
type MediaUploadResponse struct {
	*model.Media
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}
