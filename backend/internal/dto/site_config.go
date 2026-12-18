package dto

// PublicSiteConfig 只包含官网展示、SEO 和统计脚本需要的设置。
type PublicSiteConfig struct {
	SiteName       string `json:"site_name"`
	SiteLogo       string `json:"site_logo"`
	SiteFavicon    string `json:"site_favicon"`
	SeoTitle       string `json:"seo_title"`
	SeoDescription string `json:"seo_description"`
	SeoKeywords    string `json:"seo_keywords"`
	OgImage        string `json:"og_image"`
	CanonicalBase  string `json:"canonical_base"`
	// HeroTitle 是首页首屏的 H1 文案。
	// 与 SeoTitle 分开管理：SeoTitle 是搜索结果标题（含品牌后缀、长度受限），
	// HeroTitle 是页面主旨（页面里唯一且固定的 H1），两者长度与用途都不同。
	HeroTitle               string   `json:"hero_title"`
	OrganizationName        string   `json:"organization_name"`
	OrganizationDescription string   `json:"organization_description"`
	OrganizationLogo        string   `json:"organization_logo"`
	OrganizationURL         string   `json:"organization_url"`
	SameAs                  []string `json:"same_as"`
	ContactPhone            string   `json:"contact_phone"`
	ContactPhone2           string   `json:"contact_phone_2"`
	ContactEmail            string   `json:"contact_email"`
	ContactAddress          string   `json:"contact_address"`
	ContactWechat           string   `json:"contact_wechat"`
	ContactWechatMP         string   `json:"contact_wechat_mp"`
	ContactWechatVideo      string   `json:"contact_wechat_video"`
	GATrackingID            string   `json:"ga_tracking_id"`
	BaiduTongjiID           string   `json:"baidu_tongji_id"`
	CustomHeadCode          string   `json:"custom_head_code"`
	CustomBodyCode          string   `json:"custom_body_code"`
	CopyrightText           string   `json:"copyright_text"`
	ICPNumber               string   `json:"icp_number"`
	FooterTagline           string   `json:"footer_tagline"`
}
