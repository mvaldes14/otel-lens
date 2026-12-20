package metrics

import (
	"bytes"
	"strconv"
	"unicode/utf8"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"google.golang.org/protobuf/proto"
)

// The upstream text parser folds repeated count/sum rows, and drops a bucket
// without a usable le label. Decode only the opted-in families as scalar rows
// first, so constituent validation can reject the affected histogram series.
func ParseInspect(body []byte) (map[string]*dto.MetricFamily, Status) {
	if !utf8.Valid(body) {
		return parse(body)
	}
	names := append([]string{}, processorDurationProfile.names...)
	found := bytes.Contains(body, []byte(processorDurationFamily))
	for _, profile := range batchSizeProfiles {
		names = append(names, profile.name)
		found = found || bytes.Contains(body, []byte(profile.name))
	}
	if !found {
		return parse(body)
	}
	return parseWithClassicHistograms(body, names)
}

func parseWithClassicHistograms(body []byte, names []string) (map[string]*dto.MetricFamily, Status) {
	type exposition struct {
		metadata, rows bytes.Buffer
		lateType       bool
	}
	selected := make(map[string]*exposition, len(names))
	for _, name := range names {
		selected[name] = new(exposition)
	}
	var rest bytes.Buffer
	for line := range bytes.SplitAfterSeq(body, []byte("\n")) {
		token, _ := expositionToken(line)
		if len(token) > 0 && token[0] == '#' {
			kind, meta := expositionToken(bytes.TrimLeft(line, " \t")[1:])
			name, _ := expositionToken(meta)
			if dst := selected[name]; dst != nil && (kind == "TYPE" || kind == "HELP") {
				dst.lateType = dst.lateType || kind == "TYPE" && dst.rows.Len() != 0
				dst.metadata.Write(line)
				continue
			}
		} else if dst := selected[classicFamilyName(token)]; dst != nil {
			dst.rows.Write(line)
			continue
		}
		rest.Write(line)
	}
	families, status := parse(rest.Bytes())
	if status != "" && status != StatusEmpty {
		return nil, status
	}
	if families == nil {
		families = make(map[string]*dto.MetricFamily)
	}
	parser := expfmt.NewTextParser(model.LegacyValidation)
	for _, name := range names {
		src := selected[name]
		if src.rows.Len() == 0 {
			continue
		}
		// Let the existing parser unescape HELP and validate declarations. The
		// marker keeps the header-only family from being discarded by expfmt.
		src.metadata.WriteString(name + " 0\n")
		headers, err := parser.TextToMetricFamilies(&src.metadata)
		if err != nil {
			return nil, StatusMalformed
		}
		rows, err := parser.TextToMetricFamilies(&src.rows)
		if err != nil {
			return nil, StatusMalformed
		}
		f := headers[name]
		f.Metric = joinClassicRows(name, rows)
		// Bare family samples and alternative sample syntax mixed into the
		// regular exposition cannot prove this is one classic histogram.
		if src.lateType || rows[name] != nil || families[name] != nil ||
			families[name+"_bucket"] != nil || families[name+"_count"] != nil || families[name+"_sum"] != nil {
			f.Type = nil
		}
		if len(f.Metric) == 0 {
			f.Metric = []*dto.Metric{{}}
		}
		families[name] = f
	}
	if len(families) == 0 {
		return nil, StatusEmpty
	}
	return families, ""
}

func expositionToken(line []byte) (string, []byte) {
	line = bytes.TrimLeft(line, " \t")
	i := bytes.IndexAny(line, " \t{\r\n")
	if i == -1 {
		return string(line), nil
	}
	return string(line[:i]), line[i:]
}

func classicFamilyName(name string) string {
	for _, suffix := range [...]string{"_bucket", "_count", "_sum"} {
		if len(name) > len(suffix) && name[len(name)-len(suffix):] == suffix {
			return name[:len(name)-len(suffix)]
		}
	}
	return name
}

func joinClassicRows(name string, rows map[string]*dto.MetricFamily) []*dto.Metric {
	type series struct {
		row     *dto.Metric
		invalid bool
	}
	byLabel := make(map[string]*series)
	var metrics []*dto.Metric
	for _, part := range [...]string{"_count", "_sum", "_bucket"} {
		for _, row := range rows[name+part].GetMetric() {
			var labels []*dto.LabelPair
			var le *string
			for _, label := range row.GetLabel() {
				if label.GetName() == "le" {
					le = label.Value
				} else {
					labels = append(labels, label)
				}
			}
			key, ok := labelIdentity(labels)
			s := byLabel[key]
			if s == nil {
				s = &series{row: &dto.Metric{Label: labels, Histogram: &dto.Histogram{}}}
				byLabel[key] = s
				metrics = append(metrics, s.row)
			}
			value := row.GetUntyped().GetValue()
			if !ok || s.invalid || row.TimestampMs != nil || (part == "_bucket") != (le != nil) {
				s.invalid = true
				continue
			}
			h := s.row.Histogram
			switch part {
			case "_count":
				if h.SampleCount != nil || !isExactCount(value) {
					s.invalid = true
					continue
				}
				h.SampleCount = proto.Uint64(uint64(value))
			case "_sum":
				s.invalid = h.SampleSum != nil
				h.SampleSum = proto.Float64(value)
			case "_bucket":
				bound, err := strconv.ParseFloat(*le, 64)
				if err != nil || !isExactCount(value) {
					s.invalid = true
					continue
				}
				h.Bucket = append(h.Bucket, &dto.Bucket{UpperBound: proto.Float64(bound), CumulativeCount: proto.Uint64(uint64(value))})
			}
		}
	}
	for _, s := range byLabel {
		if s.invalid {
			s.row.Histogram = nil
		}
	}
	return metrics
}
