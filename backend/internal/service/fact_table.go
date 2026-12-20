package service

import (
	"slices"
	"strings"

	"mygo-immigration/backend/internal/policy"
	"mygo-immigration/backend/internal/seo"
)

type factRow struct {
	header   string
	programs []string
}

func appendDistinct(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}

// A layout only points into the original approved blocks. The client cannot
// supply policy scopes, unselected headings, cell text or new material.
func tableRows(in FactRequest) (map[string]factRow, error) {
	if len(in.TableLayouts) == 0 {
		return nil, nil
	}
	invalid := policyInvalid("表头和数据行须按原顺序相邻，列数一致，且不可复用或含空白单元格。")
	rows := make(map[string]factRow)
	cursor := 0
	for _, table := range in.TableLayouts {
		if table.Columns < 2 || table.Columns > 12 || len(table.RowBlockIDs) == 0 || len(table.RowBlockIDs) >= len(in.Blocks) {
			return nil, invalid
		}
		for cursor < len(in.Blocks) && in.Blocks[cursor].ID != table.HeaderBlockID {
			cursor++
		}
		var programs []string
		for i, id := range append([]string{table.HeaderBlockID}, table.RowBlockIDs...) {
			if cursor >= len(in.Blocks) || in.Blocks[cursor].ID != id || in.Blocks[cursor].Kind != "table_row" {
				return nil, invalid
			}
			parts := strings.Split(in.Blocks[cursor].Text, " / ")
			if len(parts) != table.Columns {
				return nil, invalid
			}
			for _, cell := range parts {
				if strings.TrimSpace(cell) == "" {
					return nil, invalid
				}
			}
			if i == 0 {
				programs = tablePrograms(parts)
			}
			rows[id] = factRow{header: table.HeaderBlockID, programs: programs}
			cursor++
		}
	}
	return rows, nil
}

// Only literal programme labels can define columns. A comparison, a sentence
// containing a programme, or a duplicate column cannot identify one subject.
func tablePrograms(parts []string) []string {
	switch searchFact(parts[0]) {
	case "项目", "计划", "事项", "条件", "类别", "比较项目", "对比维度", "比较维度", "项目名称", "对比项", "指标":
	default:
		return nil
	}
	var names []string
	for _, header := range parts[1:] {
		name := searchFact(header)
		programs := programNames(name)
		if len(programs) != 1 || slices.Contains(names, programs[0]) {
			return nil
		}
		switch name {
		case "高才通", "优才", "专才", "新CIES", "进修", "TTPS", "QMAS", "ASMTP":
			names = append(names, programs[0])
		default:
			return nil
		}
	}
	return names
}

// The first column names the topic. Give every other cell its own exact
// range, even when equal values occur in adjacent columns.
func (row factRow) cells(block seo.BodyBlock) ([]factAnchor, bool) {
	if block.ID == row.header {
		return nil, true
	}
	parts := strings.Split(block.Text, " / ")
	label := searchFact(parts[0])
	if len(programNames(label)) != 0 || foreignJurisdiction.MatchString(label) || isEB5(label) {
		return nil, false
	}
	var anchors []factAnchor
	offset := len(parts[0])
	for i, value := range parts[1:] {
		offset += len(" / ")
		text := strings.TrimSpace(value)
		start := offset + strings.Index(value, text)
		offset += len(value)
		name := row.programs[i]
		s := searchFact(text)
		other := programNames(s)
		if len(other) > 1 || len(other) == 1 && other[0] != name || foreignJurisdiction.MatchString(s) || isEB5(s) {
			return nil, false
		}
		scopes := visaIntents(name, label+" "+s)
		if len(scopes) == 0 {
			return nil, false
		}
		for _, scope := range scopes {
			anchors = append(anchors, factAnchor{
				block: block.ID, role: factRole(s), start: start, end: start + len(text),
				query: factQuery{scope: scope},
				cell:  &policy.TableCell{HeaderBlockID: row.header, Column: i + 2},
			})
		}
	}
	return anchors, true
}
