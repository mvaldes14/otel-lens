package otellens

import (
	"strings"
	"unicode/utf8"
)

const (
	reportGroupIndent     = 2
	reportComponentIndent = 4
	reportDetailIndent    = 6
	reportColumnGap       = 2
)

// reportRow contains unpadded text. Only layout rendering adds column spacing.
// Values has at most two cells; a missing value has no cell, while an observed
// zero is a formatted value.
type reportRow struct {
	Indent int
	Label  string
	Values []string
}

// reportLayout is measured once, after display names and child labels are final.
// Value columns are shared by every signal, role, child, and resource row.
type reportLayout struct {
	ValueColumn int
	PairWidth   int
}

func measureReportLayout(view reportView) reportLayout {
	layout := reportLayout{ValueColumn: reportComponentIndent + 16 + reportColumnGap}
	observe := func(row reportRow) {
		layout.ValueColumn = max(layout.ValueColumn, row.Indent+utf8.RuneCountInString(row.Label)+reportColumnGap)
		// Only the first cell of a pair needs padding. The final cell has no
		// following column to align, so its width (or detail prose) must not widen it.
		if len(row.Values) > 1 {
			layout.PairWidth = max(layout.PairWidth, utf8.RuneCountInString(row.Values[0]))
		}
	}
	for _, row := range view.Resources {
		observe(row)
	}
	for _, signal := range view.Signals {
		for _, group := range signal.Groups {
			observe(group.Header)
			for _, component := range group.Components {
				observe(component.Row)
				for _, detail := range component.Details {
					observe(detail)
				}
			}
		}
	}
	return layout
}

func (layout reportLayout) Render(row reportRow) string {
	var line strings.Builder
	line.WriteString(strings.Repeat(" ", row.Indent))
	line.WriteString(row.Label)
	if len(row.Values) > 0 {
		line.WriteString(strings.Repeat(" ", layout.ValueColumn-row.Indent-utf8.RuneCountInString(row.Label)))
		line.WriteString(row.Values[0])
		for _, value := range row.Values[1:] {
			line.WriteString(strings.Repeat(" ", layout.PairWidth-utf8.RuneCountInString(row.Values[0])+reportColumnGap))
			line.WriteString(value)
		}
	}
	return line.String()
}
