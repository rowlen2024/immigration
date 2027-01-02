package correctionengine

import (
	"strings"

	"mygo-immigration/backend/internal/seo"
)

// unsafeMerge 检查替换后的整段是否含凭据或新出现的敏感信息。
func unsafeMerge(original, merged string) bool {
	return seo.HasCredential(merged) || seo.Sensitive(merged) && !seo.Sensitive(original)
}

// checkMergedSafety 复查同一段最终保留的组合，防止片段拼出敏感信息。
func (d *draft) checkMergedSafety() {
	rows := d.result.Findings
	d.result.Findings = rows[:0]
	for len(rows) > 0 {
		n := rows[0].Line
		count := 1
		for count < len(rows) && rows[count].Line == n {
			count++
		}
		original := d.in.Lines[n]
		merged := original
		for i := count - 1; i >= 0; i-- {
			f := rows[i]
			pos := strings.Index(original, f.Quote)
			merged = merged[:pos] + f.Fix + merged[pos+len(f.Quote):]
		}
		if unsafeMerge(original, merged) {
			d.limit("【脱敏保护】" + location(n) + "合并修改后出现疑似敏感内容，已保留原文。")
		} else {
			d.result.Findings = append(d.result.Findings, rows[:count]...)
		}
		rows = rows[count:]
	}
}
