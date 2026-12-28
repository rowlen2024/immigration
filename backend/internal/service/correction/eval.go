//go:build correction_eval

package correction

import (
	ce "mygo-immigration/backend/internal/correctionengine"
	"mygo-immigration/backend/internal/model"
)

// EvalDocument 仅在隔离评测中复用正式路径，不允许从清单注入正文。
func EvalDocument(p model.Page) ([]string, []string, []string, func(ce.Result) (ce.Result, []string, error), error) {
	d, err := parse(p.Title, p.Content)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	safe, limits, err := d.masked()
	return d.lines, safe, limits, func(res ce.Result) (ce.Result, []string, error) {
		res = d.vetted(res)
		after, _, err := d.apply(res.Findings)
		return res, after, err
	}, err
}
