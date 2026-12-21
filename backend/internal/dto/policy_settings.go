package dto

type PolicySettings struct {
	Revision        uint64   `json:"revision"`
	SourceURLs      []string `json:"source_urls"`
	SourcePrefixes  []string `json:"source_prefixes"`
	MonitorEnabled  bool     `json:"monitor_enabled"`
	AutoReview      bool     `json:"auto_review"`
	ModelDailyLimit int      `json:"model_daily_limit"`
	EmbedModel      string   `json:"embed_model"`
}
