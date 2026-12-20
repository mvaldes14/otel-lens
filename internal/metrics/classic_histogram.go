package metrics

import (
	"math"
	"slices"

	dto "github.com/prometheus/client_model/go"
)

// classicHistogram represents an explicit-bucket cumulative distribution of
// nonnegative observations. Callers establish matching family/labels/source
// and adjacent captures before subtracting two validated snapshots.
type classicHistogram struct {
	count   uint64
	sum     float64
	buckets []classicBucket
}

type classicBucket struct {
	upper float64
	count uint64
}

func readClassicHistogram(m *dto.Metric) (classicHistogram, bool) {
	h := m.GetHistogram()
	if h == nil || m.TimestampMs != nil || h.SampleCount == nil || h.SampleCountFloat != nil ||
		h.GetSampleCount() >= 1<<53 || h.SampleSum == nil || !finiteOverviewValue(h.GetSampleSum()) || h.GetSampleSum() < 0 ||
		h.Schema != nil || h.ZeroThreshold != nil || h.ZeroCount != nil || h.ZeroCountFloat != nil ||
		len(h.NegativeSpan)+len(h.PositiveSpan)+len(h.NegativeDelta)+len(h.PositiveDelta)+len(h.NegativeCount)+len(h.PositiveCount) != 0 ||
		len(h.Bucket) < 2 {
		return classicHistogram{}, false
	}
	out := classicHistogram{count: h.GetSampleCount(), sum: h.GetSampleSum(), buckets: make([]classicBucket, 0, len(h.Bucket))}
	for _, b := range h.Bucket {
		if b == nil || b.UpperBound == nil || b.GetUpperBound() < 0 || math.IsNaN(b.GetUpperBound()) ||
			b.CumulativeCount == nil || b.CumulativeCountFloat != nil || b.GetCumulativeCount() > out.count {
			return classicHistogram{}, false
		}
		out.buckets = append(out.buckets, classicBucket{b.GetUpperBound(), b.GetCumulativeCount()})
	}
	slices.SortFunc(out.buckets, func(a, b classicBucket) int {
		switch {
		case a.upper < b.upper:
			return -1
		case a.upper > b.upper:
			return 1
		default:
			return 0
		}
	})
	last := out.buckets[len(out.buckets)-1]
	if !math.IsInf(last.upper, 1) || last.count != out.count {
		return classicHistogram{}, false
	}
	for i := 1; i < len(out.buckets); i++ {
		if out.buckets[i].upper <= out.buckets[i-1].upper || out.buckets[i].count < out.buckets[i-1].count {
			return classicHistogram{}, false
		}
	}
	return out, out.saneSum(out.sum)
}

func (before classicHistogram) interval(after classicHistogram) (classicHistogram, string) {
	if len(before.buckets) != len(after.buckets) {
		return classicHistogram{}, "histogram_bounds_changed"
	}
	for i, b := range before.buckets {
		if b.upper != after.buckets[i].upper {
			return classicHistogram{}, "histogram_bounds_changed"
		}
	}
	if after.count < before.count || after.sum < before.sum {
		return classicHistogram{}, "histogram_reset"
	}
	delta := classicHistogram{count: after.count - before.count, sum: after.sum - before.sum, buckets: make([]classicBucket, 0, len(after.buckets))}
	var last uint64
	for i, b := range after.buckets {
		if b.count < before.buckets[i].count {
			return classicHistogram{}, "histogram_reset"
		}
		n := b.count - before.buckets[i].count
		if n < last || n > delta.count {
			return classicHistogram{}, "invalid_histogram_interval"
		}
		delta.buckets = append(delta.buckets, classicBucket{b.upper, n})
		last = n
	}
	if !delta.saneSum(after.sum) {
		return classicHistogram{}, "invalid_histogram_interval"
	}
	return delta, ""
}

// Check the sum against the possible range implied by noncumulative bucket
// populations. Allow floating-point roundoff, including loss of precision from
// subtracting two cumulative sums. The sum never drives an estimate.
func (h classicHistogram) saneSum(scale float64) bool {
	if h.count == 0 {
		return h.sum == 0
	}
	var low, high, previousBound float64
	var previousCount uint64
	for _, b := range h.buckets {
		if n := b.count - previousCount; n != 0 {
			low += previousBound * float64(n)
			high += b.upper * float64(n)
		}
		previousBound, previousCount = b.upper, b.count
	}
	const floatEpsilon = 0x1p-52
	tolerance := (float64(len(h.buckets)) + 2) * floatEpsilon * scale
	return low-h.sum <= tolerance && h.sum-high <= tolerance
}

// estimate linearly interpolates inside a finite bucket. Use integer ranks to
// select the bucket even when a float rank would round across its boundary.
func (h classicHistogram) estimate(percent uint64) *float64 {
	if h.count == 0 || percent == 0 || percent >= 100 {
		return nil
	}
	rank := percent * h.count
	var lower float64
	var previous uint64
	for _, b := range h.buckets {
		if !finiteOverviewValue(b.upper) {
			return nil // Never substitute the last finite bound for +Inf.
		}
		if 100*b.count >= rank {
			fraction := float64(rank-100*previous) / float64(100*(b.count-previous))
			value := lower + (b.upper-lower)*fraction
			if finiteOverviewValue(value) && value >= lower && value <= b.upper {
				return &value
			}
			return nil
		}
		lower, previous = b.upper, b.count
	}
	return nil
}
