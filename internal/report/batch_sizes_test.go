package report

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

func batchSizeReport(t *testing.T, release string, names bool) InspectOverview {
	t.Helper()
	var result metrics.Result
	for i := range 4 {
		path := filepath.Join("..", "..", "testdata", "runtime", "batch-sizes", "contrib-"+release, strconv.Itoa(i+1)+".prom")
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		families, status := metrics.ParseInspect(body)
		if status != "" {
			t.Fatal(status)
		}
		slot := time.Date(2026, 2, 1, 0, 0, 2*i, 0, time.UTC)
		result.Samples = append(result.Samples, metrics.Sample{Slot: slot, CapturedAt: slot.Add(time.Duration(i+1) * time.Millisecond), Families: families})
	}
	return NewInspectOverview(result, 2*time.Second, "", names)
}

func TestBatchSizeReportIndependentAndRedacted(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		t.Run(release, func(t *testing.T) {
			r := batchSizeReport(t, release, false)
			groups := r.OperationalOverview.BatchSizeDistributions
			if len(groups) != 2 || groups[0].Unit != "items" || groups[1].Unit != "bytes" {
				t.Fatalf("unexpected groups: %+v", groups)
			}
			for _, group := range groups {
				if len(group.Series) != 2 || group.Series[0].Interval == nil || group.Series[1].Interval == nil {
					t.Fatalf("missing measured distributions: %+v", group)
				}
			}
			text := string(r.TerminalText(0, true))
			normalized := strings.Join(strings.Fields(text), " ")
			for _, want := range []string{"Batch size distributions", "P50", "batches", "wire sizes"} {
				if !strings.Contains(normalized, want) {
					t.Errorf("terminal missing %q:\n%s", want, text)
				}
			}
			for _, format := range []string{"text", "json"} {
				var out []byte
				if format == "json" {
					out, _ = r.JSON()
				} else {
					out = r.TerminalText(0, true)
				}
				for _, private := range []string{"batch/fixture", "batch/immediate", "fixture-instance", "otel_scope_name", "service_instance_id"} {
					if bytes.Contains(out, []byte(private)) {
						t.Fatalf("%s leaked %q", format, private)
					}
				}
			}
			named := string(batchSizeReport(t, release, true).TerminalText(0, true))
			if !strings.Contains(named, `("batch/fixture")`) || !strings.Contains(named, `("batch/immediate")`) {
				t.Fatalf("opt-in names missing:\n%s", named)
			}
		})
	}
}

func TestBatchSizeReportJSONShape(t *testing.T) {
	r := batchSizeReport(t, "0.166.0", false)
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Overview struct {
			Sizes []struct {
				Boundary string `json:"boundary"`
				Unit     string `json:"unit"`
				Series   []struct {
					Interval struct {
						Batches      uint64   `json:"batches"`
						From         string   `json:"from"`
						Through      string   `json:"through"`
						EstimatedP50 *float64 `json:"estimated_p50"`
					} `json:"interval"`
				} `json:"series"`
			} `json:"batch_size_distributions"`
		} `json:"operational_overview"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Overview.Sizes) != 2 || doc.Overview.Sizes[0].Boundary != "batch" || doc.Overview.Sizes[0].Unit != "items" ||
		doc.Overview.Sizes[0].Series[0].Interval.Batches != 2 || doc.Overview.Sizes[0].Series[0].Interval.From == "" ||
		doc.Overview.Sizes[0].Series[0].Interval.EstimatedP50 == nil {
		t.Fatalf("unexpected batch size JSON: %s", data)
	}
}
