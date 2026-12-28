//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  监测材料的差异提示、采集结果和失败重试记录
//
//  Date: 2026-12-23
//  Author: mixlinker

package source

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/policyfetch"
	"mygo-immigration/backend/internal/service/policy/evidence"
)

// 首处变化可能只是页首日期。另找一段涉及数值、否定、资格或过渡安排的变化，
// 只作定位提示，不能以命中或未命中关键词决定是否允许续核。
var policyChangeSignal = regexp.MustCompile(`(?i)[0-9０-９]|[￥$€£¥]|不再|不得|不准|禁止|除外|获准|資格|资格|身份|身分|过渡|過渡|暂停|生效|延期|豁免|撤销|\b(not|except|eligible|eligibility|must|shall|effective|transitional|suspended|withdrawn)\b`)

// policyChangedClause 定位首段摘要以外涉及政策效力或数值变化的条款。
func policyChangedClause(text, other, shown string) string {
	unchanged := map[string]bool{}
	for line := range strings.SplitSeq(other, "\n") {
		if len(line) > 0 {
			unchanged[line] = true
		}
	}
	for line := range strings.SplitSeq(text, "\n") {
		if unchanged[line] || strings.Contains(shown, line) {
			continue
		}
		hit := policyChangeSignal.FindStringIndex(line)
		if hit == nil {
			continue
		}
		prefix, rest := []rune(line[:hit[0]]), []rune(line[hit[0]:])
		clause := string(prefix[max(0, len(prefix)-32):]) + string(rest[:min(78, len(rest))])
		if clause != "" && !strings.Contains(shown, clause) && evidence.Text(clause, 110) {
			return clause
		}
	}
	return ""
}

// Difference 从变化位置截取不含联系方式的原有内容和当前内容。
func Difference(before, after string) string {
	a, b := []rune(before), []rune(after)
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	start := max(0, i-24)
	beforeText, afterText := string(a[start:min(len(a), i+120)]), string(b[start:min(len(b), i+120)])
	if !evidence.Text(beforeText, 160) || !evidence.Text(afterText, 160) {
		return "正文已变化。涉及联系方式或特殊格式，请打开官方原文核对。"
	}
	diff := "原文：" + beforeText + "\n现文：" + afterText
	if len(a)-i > 120 || len(b)-i > 120 {
		if prev := policyChangedClause(before, after, beforeText); prev != "" {
			diff += "\n另请核对原条款：" + prev
		}
		if next := policyChangedClause(after, before, afterText); next != "" {
			diff += "\n另请核对现条款：" + next
		}
	}
	return diff
}

// 本步骤只记录采集结果，独立的维护任务负责提取、核对与版本发布。
// 失败不覆盖最后一份可用记录，且在再次成功前禁止按来源提取。
func RecordCheck(row *model.PolicySource, uid uint64, now time.Time, material string, err error) model.PolicySourceCheck {
	event := model.PolicySourceCheck{
		SourceID:       row.ID,
		ActorID:        uid,
		CheckedAt:      now,
		PreviousDigest: row.Digest,
	}
	switch {
	case err != nil || material == "":
		row.Status = "failed"
		row.SuccessCount = 0
		row.FailureCount++
		row.LastError = policyfetch.Failure(err)
		if row.LastError == "" {
			row.LastError = "未取得完整原文"
		}
		row.NextCheckAt = now.Add(RetryDelay(*row))
	default:
		body := policyfetch.PolicyText(material)
		previous := policyfetch.PolicyText(row.Material)
		event.Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
		if row.Digest != "" && previous == body {
			// 沿用旧摘要，避免升级时把同一份正文判为新证据。
			event.Digest = row.Digest
		}
		row.FailureCount, row.LastError = 0, ""
		if event.Digest == row.Digest {
			row.SuccessCount++
		} else {
			row.SuccessCount = 1
		}
		switch {
		case row.Digest == "":
			row.Status = "baseline"
		case event.Digest == row.Digest:
			row.Status = "unchanged"
		default:
			row.Status = "changed"
			before := policyfetch.PolicyText(row.ConfirmedMaterial)
			if before == "" {
				before = previous
			}
			event.Difference = Difference(before, body)
			if event.Digest == row.ConfirmedDigest {
				event.Difference = "正文已恢复至上次确认的版本，请核对期间变动。"
			}
			row.Difference, row.ChangedAt = event.Difference, &now
		}
		row.Material, row.Digest, row.CheckedAt = material, event.Digest, &now
	}
	event.Status = row.Status
	return event
}
