package maintenance

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/ai"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// 明示废止与申请、付款或过渡期限分开处理。非确定性表述保留人工判断。
var (
	ending          = regexp.MustCompile(`(?i)废止|廢止|正式终止|正式終止|全面终止|全面終止|不再有效|停止施行|停止实施|停止實施|\b(repealed|revoked|abolished|terminated|discontinued|ceases? to (apply|have effect)|no longer in force)\b`)
	uncertainEnding = regexp.MustCompile(`(?i)不予|尚未|不(?:会|會|再)?(?:废止|廢止|终止|終止)|并未|並未|拟|擬|可能|暂时|暫時|部分|除外|\b(not|never|except|unless|may|might|could|proposed|proposal|partially|temporarily|if)\b`)
	mayDate         = regexp.MustCompile(`(?i)\b(?:may [0-9]{1,2}, [0-9]{4}|[0-9]{1,2} may [0-9]{4})\b`)
)

func isTermination(raw string) bool {
	var action struct {
		Action string `json:"action"`
	}
	return json.Unmarshal([]byte(raw), &action) == nil && action.Action == "retire"
}

// parseTermination 仅接受同一已核准原件中逐字可定位的明确废止条款。
// 保留已发布的范围和所有其他来源，不允许在废止时一并改写事实。
func parseTermination(raw string, old *policy.Rule, sources []Material, today string, out *Decision) bool {
	var action, until, quote string
	var index int
	if !officialFields(officialReply(raw), map[string]any{
		"action": &action, "valid_until": &until, "source_index": &index, "quote": &quote,
	}) || action != "retire" || index < 1 || index > len(sources) || len(sources) != len(old.Sources) {
		return false
	}
	d := *old
	d.Sources = append([]policy.Source(nil), old.Sources...)
	d.ValidUntil = until
	ref := &d.Sources[index-1]
	ref.URL = policyfetch.ResourceURL(ref.URL)
	ref.Quote = quote
	if !evidence.LocateQuote(sources[index-1].Text, ref) || !validEnd(*old, d, sources, today) {
		return false
	}
	*out = Decision{Action: action, Rule: d}
	return true
}

// validEnd 在评估时和提交锁内各核对一次，验证原件、日期与被终止事项之间的绑定。
func validEnd(old, d policy.Rule, documents []Material, today string) bool {
	if old.Scope != d.Scope || old.ValidFrom != d.ValidFrom || !evidence.Date(d.ValidUntil) ||
		d.ValidUntil <= old.ValidFrom || d.ValidUntil > today || len(documents) != len(d.Sources) || len(old.Sources) != len(d.Sources) {
		return false
	}
	matches := 0
	for i, ref := range d.Sources {
		doc := documents[i]
		if policyfetch.ResourceURL(ref.URL) != policyfetch.ResourceURL(doc.URL) || policyfetch.ResourceURL(old.Sources[i].URL) != policyfetch.ResourceURL(doc.URL) {
			return false
		}
		if ref == old.Sources[i] {
			continue
		}
		// 废止日须逐字出现在条款中。只写最后申请日的证据不能据此推算次日整体废止。
		if ref.Authority != old.Sources[i].Authority || !evidence.Text(ref.Quote, 280) || officialCommand.MatchString(ref.Quote) ||
			!ending.MatchString(ref.Quote) || uncertainEnding.MatchString(mayDate.ReplaceAllString(ref.Quote, "")) || !officialHasDate(ref.Quote, d.ValidUntil, false) {
			return false
		}
		if status, _ := evidence.SourceExcerpt(doc.Text, ref); status != "ok" {
			return false
		}
		matches++
	}
	return matches == 1
}

// retire 复用现有撤回事件，使列表、历史检索、文章影响和防止重复入库遵守同一边界。
func (t policyTask[C]) retire(r *repository.PolicyRepo, d policy.Rule, now time.Time) error {
	if t.p.Version != t.p.CurrentVersion || t.head.State != "published" || t.head.Draft != nil ||
		!validEnd(t.p.Snapshot, d, t.check.Material, evidence.Day(now)) {
		return ai.ErrConflict
	}
	var reason string
	for i, ref := range d.Sources {
		if ref != t.p.Snapshot.Sources[i] {
			reason = fmt.Sprintf("系统独立核对确认整项政策自 %s 起失效。依据 %d 的终止条款「%s」", d.ValidUntil, i+1, ref.Quote)
		}
	}
	t.head.State = "withdrawn"
	t.head.DraftRevision++
	if err := r.Save(&t.head); err != nil {
		return err
	}
	m := t.p.Maintenance
	m.Blocked = false
	m.PolicyRun = model.PolicyRun{Status: "historical", Reason: "官方已明确终止该事项"}
	if err := r.SaveMaintenance(&m); err != nil {
		return err
	}
	return r.Record(&model.PolicyEvent{PolicyID: t.head.ID, Version: t.p.Version, DraftRevision: t.head.DraftRevision, Action: "withdraw", ActorID: 0, Reason: reason, EventAt: now})
}
