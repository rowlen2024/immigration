//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  正文审核结果的脱敏诊断

package ai

// ReviewFailure 只传枚举。不能直接记录 JSON 解码错误，错误可能包含模型返回的字段和值。
type ReviewFailure uint8

const (
	ReviewSize ReviewFailure = iota + 1
	ReviewJSON
	ReviewKeys
	ReviewSchema
	ReviewBatch
	ReviewNext
	ReviewPosition
	ReviewCount
	ReviewIssues
	ReviewIssueRisk
	ReviewReason
	ReviewReasonRisk
	ReviewTextRisk
	ReviewEvidence
)

var reviewFailures = map[ReviewFailure]struct {
	code, message string
}{
	ReviewSize:       {"review_size", "审核回复过长，请缩小单批内容后再核对。"},
	ReviewJSON:       {"review_json", "审核回复不是完整的单个 JSON 对象，请检查模型输出设置。"},
	ReviewKeys:       {"review_keys", "审核回复包含重复字段或嵌套过深，未采用本批结果。"},
	ReviewSchema:     {"review_schema", "审核回复的字段或类型不符合要求，请检查审核技能和模型输出格式。"},
	ReviewBatch:      {"review_batch", "审核回复与当前批次不匹配，请核对任务版本。"},
	ReviewNext:       {"review_next", "审核回复没有给出有效的后续处理方式，未采用本批结果。"},
	ReviewPosition:   {"review_position", "审核回复引用了本批以外的位置，请重新核对本批。"},
	ReviewCount:      {"review_count", "审核回复没有提供逐句结果或位置数量超限。"},
	ReviewIssues:     {"review_issues", "审核回复的整篇意见格式、数量或长度不符合要求。"},
	ReviewIssueRisk:  {"review_issue_risk", "模型返回的整篇意见未通过材料安全检查，未采用本批结果。"},
	ReviewReason:     {"review_reason", "审核回复中有待核位置未说明原因。"},
	ReviewReasonRisk: {"review_reason_risk", "模型返回的逐句原因未通过安全或长度检查。"},
	ReviewTextRisk:   {"review_text_risk", "审核回复中的位置或原句未通过安全或长度检查。"},
	ReviewEvidence:   {"review_evidence", "审核回复中的依据编号格式或数量不符合要求。"},
}

func (f ReviewFailure) Error() string {
	if info, ok := reviewFailures[f]; ok {
		return info.message
	}
	return ErrBadRequest.Error()
}

func (f ReviewFailure) Unwrap() error {
	switch f {
	case ReviewIssueRisk, ReviewReasonRisk, ReviewTextRisk, ReviewEvidence:
		return ErrBlocked
	default:
		return ErrBadRequest
	}
}
