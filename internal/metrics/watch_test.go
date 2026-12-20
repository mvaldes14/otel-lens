package metrics

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	dto "github.com/prometheus/client_model/go"
)

const watchTestEndpoint = "http://collector.invalid"

func watchTestSample(slot time.Time) Sample {
	return Sample{CapturedAt: slot, Families: map[string]*dto.MetricFamily{}}
}

func TestWatchBoundsHistoryAndStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var snapshots []Result
		err := watch(t.Context(), watchTestEndpoint, Options{10 * time.Minute, 5 * time.Second, time.Second},
			func(result Result) bool {
				snapshots = append(snapshots, result)
				return len(snapshots) == 125
			},
			func(ctx context.Context) (Sample, Status) {
				return watchTestSample(time.Now()), ""
			})
		if err != nil {
			t.Fatal(err)
		}
		last := snapshots[len(snapshots)-1]
		if len(snapshots) != 125 || len(last.Samples) != watchHistorySlots {
			t.Fatalf("snapshots=%d retained=%d", len(snapshots), len(last.Samples))
		}
		if first := last.Samples[0].Slot; first.Before(start) {
			t.Fatalf("unexpected retained start %v", first)
		}
		for i := 1; i < len(last.Samples); i++ {
			if !last.Samples[i].Slot.After(last.Samples[i-1].Slot) {
				t.Fatal("samples are not ordered")
			}
		}
	})
}

func TestWatchSkipsElapsedSlotsWithoutCatchUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		var snapshots []Result
		err := watch(t.Context(), watchTestEndpoint, Options{time.Minute, 5 * time.Second, 20 * time.Second},
			func(result Result) bool {
				snapshots = append(snapshots, result)
				return len(snapshots) == 2
			},
			func(ctx context.Context) (Sample, Status) {
				calls++
				if calls == 1 {
					time.Sleep(12 * time.Second)
				}
				return watchTestSample(time.Now()), ""
			})
		if err != nil || calls != 2 {
			t.Fatalf("calls=%d error=%v", calls, err)
		}
		last := snapshots[len(snapshots)-1]
		if len(last.Samples) != 2 || len(last.Diagnostics) != 2 {
			t.Fatalf("unexpected sample/diagnostic counts: %+v", last)
		}
		for _, d := range last.Diagnostics {
			if d.Status != StatusSkipped {
				t.Fatalf("unexpected diagnostic: %+v", d)
			}
		}
		if last.Samples[1].Slot.Sub(last.Samples[0].Slot) != 15*time.Second {
			t.Fatalf("unexpected slots: %v", last.Samples)
		}
	})
}

func TestWatchFailureRecoveryAndDiagnosticBound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		var last Result
		err := watch(t.Context(), watchTestEndpoint, Options{time.Minute, time.Second, time.Second},
			func(result Result) bool {
				last = result
				return calls >= 130
			},
			func(context.Context) (Sample, Status) {
				calls++
				if calls <= 129 {
					return Sample{}, StatusMalformed
				}
				return watchTestSample(time.Now()), ""
			})
		if err != nil {
			t.Fatal(err)
		}
		if len(last.Samples) != 1 || len(last.Diagnostics) != watchHistorySlots {
			t.Fatalf("samples=%d diagnostics=%d", len(last.Samples), len(last.Diagnostics))
		}
	})
}

func TestWatchCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		err := watch(ctx, watchTestEndpoint, Options{time.Minute, time.Second, time.Second},
			func(Result) bool {
				calls++
				if calls == 2 {
					cancel()
				}
				return false
			},
			func(context.Context) (Sample, Status) { return watchTestSample(time.Now()), "" })
		if !errors.Is(err, context.Canceled) || calls != 2 {
			t.Fatalf("calls=%d error=%v", calls, err)
		}
	})
}

func TestWatchRejectsInvalidBounds(t *testing.T) {
	for _, tc := range []struct {
		opts Options
		want error
	}{
		{Options{10*time.Minute + time.Second, 5 * time.Second, time.Second}, ErrOptions},
		{Options{10 * time.Minute, time.Second, time.Second}, ErrSampleBudget},
		{Options{time.Minute, time.Second, 0}, ErrOptions},
	} {
		if err := watch(t.Context(), watchTestEndpoint, tc.opts, func(Result) bool { return true }, nil); !errors.Is(err, tc.want) {
			t.Fatalf("opts=%+v got=%v want=%v", tc.opts, err, tc.want)
		}
	}
}
