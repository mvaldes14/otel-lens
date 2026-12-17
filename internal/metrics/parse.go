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
			labels := slices.Clone(metric.Label)
			slices.SortFunc(labels, func(a, b *dto.LabelPair) int {
				return strings.Compare(a.GetName(), b.GetName())
			})
			var key []byte
			for i, label := range labels {
				if i > 0 && labels[i-1].GetName() == label.GetName() {
					return nil, StatusMalformed
				}
				key = strconv.AppendQuote(key, label.GetName())
				key = strconv.AppendQuote(key, label.GetValue())
			}
			id := string(key)
			if _, ok := seen[id]; ok {
				return nil, StatusMalformed
			}
			seen[id] = struct{}{}
		}
	}
	return families, ""
}
