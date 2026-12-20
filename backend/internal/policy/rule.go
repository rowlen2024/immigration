package policy

import (
	"bytes"
	"encoding/json"
	"errors"
)

// Rule is an immutable snapshot once published. Dates are civil YYYY-MM-DD
// values in the jurisdiction's calendar. The upper bound is exclusive.
type Rule struct {
	Scope
	Title            string   `json:"title"`
	Conditions       string   `json:"conditions"`
	Exceptions       string   `json:"exceptions"`
	Conclusion       string   `json:"conclusion"`
	EffectiveOn      string   `json:"effective_on,omitempty"`
	ValidFrom        string   `json:"valid_from"`
	ValidUntil       string   `json:"valid_until"`
	CheckedAt        string   `json:"checked_at"`
	ReviewDueAt      string   `json:"review_due_at"`
	Sources          []Source `json:"sources"`
	Example          string   `json:"example"`
	Counterexample   string   `json:"counterexample"`
	clearEffectiveOn bool
}

// Older editors omit effective_on. Only an explicit empty string clears a
// previously verified date. This intent is never part of a stored snapshot.
func (r *Rule) UnmarshalJSON(data []byte) error {
	type fields Rule
	var input struct {
		fields
		Date json.RawMessage `json:"effective_on"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return err
	}
	v := Rule(input.fields)
	if input.Date != nil {
		if bytes.Equal(input.Date, []byte("null")) {
			return errors.New("effective_on must be a string")
		}
		if err := json.Unmarshal(input.Date, &v.EffectiveOn); err != nil {
			return err
		}
		v.clearEffectiveOn = v.EffectiveOn == ""
	}
	*r = v
	return nil
}

func (r *Rule) InheritsEffectiveOn() bool {
	return r.EffectiveOn == "" && !r.clearEffectiveOn
}
