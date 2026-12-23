package otellens

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestReportSharedValueColumns(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		result                  result
		valueColumn, pairColumn int
	}{
		{"compact_resources_queue", reportCompactResourcesQueue(), 22, 36},
		{"long_values", reportLongValues(), 22, 55},
		{"mixed_widths", reportMixedWidths(), 22, 38},
		{"long_names", reportLongNames(), 45, 68},
		{"missing_measurements", reportMissingMeasurements(), 25, 45},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertReportValueColumns(t, report(tc.result), tc.valueColumn, tc.pairColumn)
		})
	}
}

// Check actual output rune indices, independently of the layout measurements and
// golden files. The queue separator is multibyte but occupies one display column.
func assertReportValueColumns(t *testing.T, output string, valueColumn, pairColumn int) {
	t.Helper()
	cells := regexp.MustCompile(`\S.*?(?: {2,}|$)`)
	values, pairs := 0, 0
	for _, line := range strings.Split(output, "\n") {
		if !strings.HasPrefix(line, "  ") {
			continue
		}
		indices := cells.FindAllStringIndex(line, -1)
		if len(indices) > 1 {
			values++
			if got := utf8.RuneCountInString(line[:indices[1][0]]); got != valueColumn {
				t.Errorf("first value at column %d, want %d: %q", got, valueColumn, line)
			}
		}
		if len(indices) > 2 {
			pairs++
			if got := utf8.RuneCountInString(line[:indices[2][0]]); got != pairColumn {
				t.Errorf("second value at column %d, want %d: %q", got, pairColumn, line)
			}
		}
	}
	if values == 0 || pairs == 0 {
		t.Fatalf("column assertions did not exercise values and pairs: %d, %d", values, pairs)
	}
}

func TestReportLayoutMeasuresAllSignalsBeforeRendering(t *testing.T) {
	r := reportMixedWidths()
	// Only the last signal has the longest label and incoming value. Earlier
	// signals, resource rows, and headers must still use these shared widths.
	r.components = append(r.components, reportProcessorMeasurement(strings.Repeat("p", 40), "traces", 123456789012345.6, 1))
	assertReportValueColumns(t, report(r), 46, 69)

	// A severity-prefixed child label also participates in the shared width.
	r = reportMixedWidths()
	r.components = append(r.components, measurement{
		component: "failed", role: "exporter", signal: "traces",
		failures: map[string]failureMeasurement{counterViewKey("traces", "enqueue"): {rate: 1, total: 1}},
	})
	r.issues = append(r.issues, issue{component: "failed", signal: "traces", kind: "enqueue", severity: "CRITICAL"})
	assertReportValueColumns(t, report(r), 33, 49)
}

func TestReportLayoutMeasuresResourceAndQueueValues(t *testing.T) {
	// A long CPU value sets the shared peak column even with no processor pairs.
	r := reportCompactResourcesQueue()
	r.cpuAvg, r.cpuPeak = 123456.789, 234567.891
	assertReportValueColumns(t, report(r), 22, 44)

	// A longer queue occupancy expands that column for resources as well.
	assertReportValueColumns(t, report(reportLongValues()), 22, 55)
}

func TestReportLayoutLongSecondCellDoesNotWidenPair(t *testing.T) {
	rows := []reportRow{
		{Indent: 2, Label: "CPU", Values: []string{"0 mCPU avg", "1 mCPU peak"}},
		{Indent: 2, Label: "Memory RSS", Values: []string{"1 MiB", "2 MiB peak"}},
	}
	view := reportView{Resources: rows}
	before := measureReportLayout(view)
	rows[1].Values[1] = strings.Repeat("9", 80) + " MiB peak"
	after := measureReportLayout(view)
	if after != before || after.PairWidth != len("0 mCPU avg") {
		t.Fatalf("long final cell changed layout: before=%+v, after=%+v", before, after)
	}
	var output strings.Builder
	for _, row := range rows {
		line := after.Render(row)
		if !strings.HasSuffix(line, row.Values[1]) {
			t.Fatalf("final cell was truncated or padded: %q", line)
		}
		output.WriteString(line + "\n")
	}
	assertReportValueColumns(t, output.String(), 22, 34)
}

func TestReportLayoutRender(t *testing.T) {
	layout := reportLayout{ValueColumn: 22, PairWidth: 14}
	for _, tc := range []struct {
		name string
		row  reportRow
		want string
	}{
		{"header", reportRow{Indent: 2, Label: "Processors", Values: []string{"In (records/s)", "Out (records/s)"}}, "  Processors          In (records/s)  Out (records/s)"},
		{"paired_zero", reportRow{Indent: 4, Label: "batch", Values: []string{"0.0", "<0.1"}}, "    batch             0.0             <0.1"},
		{"missing", reportRow{Indent: 4, Label: "batch"}, "    batch"},
		{"queue", reportRow{Indent: 6, Label: "CRITICAL Queue", Values: []string{"98/100 · 98%", "99% peak · pressure ongoing"}}, "      CRITICAL Queue  98/100 · 98%    99% peak · pressure ongoing"},
		{"cpu", reportRow{Indent: 2, Label: "CPU", Values: []string{"41 mCPU avg", "48 mCPU peak"}}, "  CPU                 41 mCPU avg     48 mCPU peak"},
		{"memory", reportRow{Indent: 2, Label: "Memory RSS", Values: []string{"197 MiB", "205 MiB peak"}}, "  Memory RSS          197 MiB         205 MiB peak"},
		{"unicode_label", reportRow{Indent: 4, Label: "café", Values: []string{"1.0"}}, "    café              1.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := layout.Render(tc.row); got != tc.want {
				t.Fatalf("Render() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReportMissingMeasurementsAreNotZero(t *testing.T) {
	out := report(reportMissingMeasurements())
	for _, label := range []string{"failure-only", "historical", "queue-only"} {
		if strings.Count(out, "    "+label+"\n") != 3 {
			t.Errorf("missing rate for %s was rendered as a value or row was lost:\n%s", label, out)
		}
	}
	if strings.Contains(out, "outgoing-only-hidden") {
		t.Fatal("outgoing-only processor became visible")
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "    incoming-only ") && strings.Join(strings.Fields(line), " ") != "incoming-only 0.0" {
			t.Errorf("incoming zero or missing outgoing rate changed: %q", line)
		}
		if strings.HasPrefix(line, "    unmatched-intervals ") && strings.Join(strings.Fields(line), " ") != "unmatched-intervals 2.0" {
			t.Errorf("unmatched outgoing interval rendered: %q", line)
		}
	}
}
