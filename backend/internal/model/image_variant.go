package model

// ImageVariantInfo 描述主图或变体的 URL 和实际像素尺寸。
type ImageVariantInfo struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}
