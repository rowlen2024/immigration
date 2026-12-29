// Package policy 定义政策知识库与自动复核共用的依据和适用范围。
package policy

type Source struct {
	Authority string `json:"authority"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Section   string `json:"section"`
	Quote     string `json:"quote"`
	Language  string `json:"language"`
	IssuedOn  string `json:"issued_on"`
}

type Scope struct {
	Jurisdiction string `json:"jurisdiction"`
	Program      string `json:"program"`
	Topic        string `json:"topic"`
	SubjectType  string `json:"subject_type"`
	EventType    string `json:"event_type"`
}
