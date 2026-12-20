package policy

import "time"

// FactHint narrows an existing reference. It is never a source of evidence.
type FactHint struct {
	Scope
	FactRef    string `json:"fact_ref"`
	EventDate  string `json:"event_date"`
	Historical bool   `json:"historical"`
}

type FactBinding struct {
	FactRef     string   `json:"fact_ref"`
	EvidenceIDs []string `json:"evidence_ids"`
}

type FactContext struct {
	FactRevision string        `json:"fact_revision"`
	Bindings     []FactBinding `json:"bindings"`
}

const (
	Guided = "guided"
	Clause = "clause"
)

func IsGuided(mode string) bool { return mode == Guided || mode == Clause }

// ReviewOptions is part of the approved body digest, not the model payload.
type ReviewOptions struct {
	ReviewMode   *string       `json:"review_mode,omitempty"`
	TableLayouts []TableLayout `json:"table_layouts,omitempty"`
}

func (o ReviewOptions) Valid() bool {
	if o.ReviewMode == nil {
		return o.TableLayouts == nil
	}
	return IsGuided(*o.ReviewMode) && (o.TableLayouts == nil || len(o.TableLayouts) > 0 && len(o.TableLayouts) <= 12)
}

type TableLayout struct {
	HeaderBlockID string   `json:"header_block_id"`
	RowBlockIDs   []string `json:"row_block_ids"`
	Columns       int      `json:"columns"`
}

type TableCell struct {
	HeaderBlockID string `json:"header_block_id"`
	Column        int    `json:"column"`
}

type Coverage struct {
	BlockCount      int      `json:"block_count"`
	FactCount       int      `json:"fact_count"`
	OmittedBlockIDs []string `json:"omitted_block_ids"`
	Reasons         []string `json:"reasons"`
	AssessedCount   *int     `json:"assessed_count,omitempty"`
	FindingCount    *int     `json:"finding_count,omitempty"`
	ReturnedCount   *int     `json:"returned_count,omitempty"`
}

type Fact struct {
	Span        *Span      `json:"span,omitempty"`
	Actor       *Actor     `json:"actor,omitempty"`
	ContextKind string     `json:"context_kind,omitempty"`
	TableCell   *TableCell `json:"table_cell,omitempty"`
	FactRef     string     `json:"fact_ref"`
	BlockID     string     `json:"block_id"`
	Quote       string     `json:"quote"`
	Role        string     `json:"role"`
	Scope       Scope      `json:"scope"`
	EventDate   string     `json:"event_date"`
	Historical  bool       `json:"historical"`
	Status      string     `json:"status"`
	Reason      string     `json:"reason"`
	Missing     []string   `json:"missing"`
	Checks      []Check    `json:"checks"`
}

type FactMatch struct {
	ReviewMode   string     `json:"review_mode,omitempty"`
	Coverage     *Coverage  `json:"coverage,omitempty"`
	Facts        []Fact     `json:"facts"`
	Complete     bool       `json:"complete"`
	FactRevision string     `json:"fact_revision,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
}
