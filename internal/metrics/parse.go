package metrics

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

func parse(body []byte) (map[string]*dto.MetricFamily, Status) {
	if !utf8.Valid(body) {
		return nil, StatusMalformed
	}
	parser := expfmt.NewTextParser(model.LegacyValidation)
	families, err := parser.TextToMetricFamilies(bytes.NewReader(body))
	if err != nil {
		return nil, StatusMalformed // Parser errors may include raw labels/values.
	}
	if len(families) == 0 {
		return nil, StatusEmpty
	}
	for _, family := range families {
		seen := make(map[string]struct{}, len(family.Metric))
		for _, metric := range family.Metric {
			id, ok := labelIdentity(metric.GetLabel())
			if !ok {
				return nil, StatusMalformed
			}
			if _, ok := seen[id]; ok {
				return nil, StatusMalformed
			}
			seen[id] = struct{}{}
		}
	}
	return families, ""
}

// labelValue returns a label's value without exposing raw labels in reports.
func labelValue(m *dto.Metric, name string) string {
	for _, l := range m.GetLabel() {
		if l.GetName() == name {
			return l.GetValue()
		}
	}
	return ""
}

func labelMap(m *dto.Metric) map[string]string {
	labels := make(map[string]string, len(m.GetLabel()))
	for _, label := range m.GetLabel() {
		labels[label.GetName()] = label.GetValue()
	}
	return labels
}

// labelIdentity canonicalizes the complete set; its output is never displayable.
func labelIdentity(source []*dto.LabelPair) (string, bool) {
	labels := slices.Clone(source)
	slices.SortFunc(labels, func(a, b *dto.LabelPair) int {
		return strings.Compare(a.GetName(), b.GetName())
	})
	var key []byte
	for i, label := range labels {
		if label.GetName() == "" || (i > 0 && labels[i-1].GetName() == label.GetName()) {
			return "", false
		}
		key = strconv.AppendQuote(key, label.GetName())
		key = strconv.AppendQuote(key, label.GetValue())
	}
	return string(key), true
}
