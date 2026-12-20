// Package policy defines the public, verified evidence shared by editors and AI services.
// It contains no database, gateway or editor dependencies.
package policy

import "time"

type Source struct {
	Authority string `json:"authority"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Section   string `json:"section"`
	Quote     string `json:"quote"`
	Language  string `json:"language"`
	IssuedOn  string `json:"issued_on"`
}

// Context is a receipt, never a client-supplied policy.
type Context struct {
	MatchRevision string   `json:"match_revision"`
	EvidenceIDs   []string `json:"evidence_ids"`
}

type Scope struct {
	Jurisdiction string `json:"jurisdiction"`
	Program      string `json:"program"`
	Topic        string `json:"topic"`
	SubjectType  string `json:"subject_type"`
	EventType    string `json:"event_type"`
}

type MatchRequest struct {
	Scope
	Scene         string `json:"scene"`
	Text          string `json:"text"`
	EventDate     string `json:"event_date"`
	Historical    bool   `json:"historical"`
	MatchRevision string `json:"match_revision"`
}

type Check struct {
	ID           string   `json:"id"`
	Version      uint64   `json:"version"`
	Title        string   `json:"title"`
	Jurisdiction string   `json:"jurisdiction"`
	Program      string   `json:"program"`
	Topic        string   `json:"topic"`
	SubjectType  string   `json:"subject_type"`
	EventType    string   `json:"event_type"`
	ValidFrom    string   `json:"valid_from"`
	ValidUntil   string   `json:"valid_until"`
	EffectiveOn  string   `json:"effective_on,omitempty"`
	Conclusion   string   `json:"conclusion"`
	Conditions   string   `json:"conditions"`
	Exceptions   string   `json:"exceptions"`
	CheckedAt    string   `json:"checked_at"`
	Sources      []Source `json:"sources"`
}

type MatchResult struct {
	Status        string     `json:"status"`
	Reason        string     `json:"reason"`
	MatchRevision string     `json:"match_revision,omitempty"`
	Checks        []Check    `json:"checks"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
}
