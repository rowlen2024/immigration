package seo

import "strings"

type Materials struct {
	Partial  bool
	Projects []ProjectMaterial
}

type ProjectMaterial struct {
	Ref         string `json:"ref"`
	Name        string `json:"name"`
	Country     string `json:"country"`
	Tagline     string `json:"tagline"`
	TargetCrowd string `json:"target_crowd"`
}

func (p ProjectMaterial) Text() string {
	return strings.Join([]string{p.Name, p.Country, p.Tagline, p.TargetCrowd}, "。")
}

func (p ProjectMaterial) Safe() bool {
	return validText(p.Name, 128) && plain(p.Text(), 700) && !Sensitive(p.Text()) && !Sensitive(p.Name+p.Country+p.Tagline+p.TargetCrowd)
}

type ContextBasis struct {
	Ref   string `json:"ref"`
	Quote string `json:"quote"`
}

type Issue struct {
	Code     string `json:"code"`
	Field    string `json:"field"`
	Segment  string `json:"segment"`
	Quote    string `json:"quote"`
	Reason   string `json:"reason"`
	Blocking bool   `json:"blocking"`
}
