package dto

type SearchResults struct {
	FAQs  []FAQItem     `json:"faqs"`
	Pages []RelatedPage `json:"pages"`
}
