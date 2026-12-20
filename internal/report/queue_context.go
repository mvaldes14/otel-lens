package report

import (
	"fmt"
	"io"
	"slices"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
)

// queueContext reports observations side by side, not matches between
// components. In particular, RSS is shown once per interval, never per queue.
type queueContext struct {
	Relationship        string                 `json:"relationship"`
	CollectorContinuity string                 `json:"collector_continuity"`
	ReceiverRefusals    []receiverQueueContext `json:"receiver_refusals,omitempty"`
	ProcessRSS          []rssQueueContext      `json:"process_rss,omitempty"`
}

type receiverQueueContext struct {
	inspectWindow
	Signal   string                 `json:"signal"`
	Refusals []contextRefusal       `json:"refusals"`
	Pressure []contextQueuePressure `json:"queue_pressure"`
}

type contextRefusal struct {
	Rule      rules.ID `json:"rule"`
	Scope     string   `json:"scope"`
	Component string   `json:"component,omitempty"`
	Series    string   `json:"rule_series"`
	Unit      string   `json:"unit"`
	Delta     float64  `json:"delta"`

	componentName string // text opt-in only
}

type contextQueue struct {
	Scope       string `json:"scope"`
	Component   string `json:"component"`
	QueueSeries string `json:"queue_series"`

	componentName string // text opt-in only
}

func (q contextQueue) terminalLabel() string {
	return withComponentName(q.Component+" "+q.QueueSeries, q.componentName)
}

type contextQueuePressure struct {
	contextQueue
	Window rules.QueueWindow `json:"window"`
}

type rssQueueContext struct {
	inspectWindow
	RSS    contextRSS           `json:"rss"`
	Growth []contextQueueGrowth `json:"queue_growth"`
}

type contextRSS struct {
	Scope       string  `json:"scope"`
	Series      string  `json:"series"`
	ChangeBytes float64 `json:"change_bytes"`
}

type contextQueueGrowth struct {
	contextQueue
	Signal  string  `json:"signal"`
	NetRate float64 `json:"net_rate_queue_units_per_second"`
}

func projectQueueContext(windows []metrics.CollectorWindow, groups []metrics.OverviewGroup, labels map[metrics.OverviewComponent]string,
	pressure map[string]rules.QueuePressureReport, counters []inspectCounterRule, names *metrics.ComponentNameEvidence) *queueContext {
	if len(windows) == 0 {
		return nil
	}
	verified := make(map[inspectWindow]metrics.CollectorWindow, len(windows))
	for _, w := range windows {
		verified[inspectWindow{w.From, w.Through}] = w
	}
	refusals := contextualRefusals(counters, verified, names)
	rss := contextualRSS(groups, verified)
	if len(refusals)+len(rss) == 0 {
		return nil
	}
	for _, group := range groups {
		if !group.Kind.IsQueue() {
			continue
		}
		receiver := refusals[group.Signal]
		for i, queue := range group.Series {
			var growth *rssQueueContext
			trend, _ := queue.QueueTrend()
			if trend != nil && trend.Value > 0 {
				growth = rss[queuePairWindow(*trend)]
			}
			if len(receiver) == 0 && growth == nil {
				continue
			}
			pairs := queue.InvestigationQueuePairs()
			pairs = slices.DeleteFunc(pairs, func(pair metrics.OverviewWindow) bool {
				return !queue.MatchesCollector(verified[queuePairWindow(pair)])
			})
			if len(pairs) == 0 {
				continue
			}
			q := contextQueue{Scope: "exporter", Component: labels[queue.Identity.Component()], QueueSeries: overviewSeriesLabel(i)}
			if len(receiver) != 0 {
				for _, target := range pressure[group.Signal].Targets {
					for _, w := range target.PressureWindowsForSeries(queue, pairs) {
						for _, pair := range pairs {
							p := queuePairWindow(pair)
							if c := receiver[p]; c != nil && !p.From.Before(w.From) && !p.Through.After(w.Through) {
								q.componentName = validComponentName(queue.ComponentID(names, w.From, w.Through))
								c.Pressure = append(c.Pressure, contextQueuePressure{q, w})
							}
						}
					}
				}
			}
			if growth != nil && slices.ContainsFunc(pairs, func(pair metrics.OverviewWindow) bool { return queuePairWindow(pair) == growth.inspectWindow }) {
				q.componentName = validComponentName(queue.ComponentID(names, growth.From, growth.Through))
				growth.Growth = append(growth.Growth, contextQueueGrowth{q, group.Signal, trend.Value})
			}
		}
	}
	context := queueContext{Relationship: "co_temporal_only", CollectorContinuity: "observed_target_info"}
	for _, w := range windows {
		p := inspectWindow{w.From, w.Through}
		for _, signal := range []string{"logs", "metrics", "traces"} {
			if c := refusals[signal][p]; c != nil && len(c.Pressure) > 0 {
				context.ReceiverRefusals = append(context.ReceiverRefusals, *c)
			}
		}
		if c := rss[p]; c != nil && len(c.Growth) > 0 {
			context.ProcessRSS = append(context.ProcessRSS, *c)
		}
	}
	if len(context.ReceiverRefusals)+len(context.ProcessRSS) == 0 {
		return nil
	}
	return &context
}

func contextualRefusals(counters []inspectCounterRule, verified map[inspectWindow]metrics.CollectorWindow, names *metrics.ComponentNameEvidence) map[string]map[inspectWindow]*receiverQueueContext {
	bySignal := make(map[string]map[inspectWindow]*receiverQueueContext)
	for _, rule := range counters {
		if rule.Scope != "receiver" {
			continue
		}
		signal := rule.Signal
		if signal == "" {
			signal = "logs"
		}
		contexts := bySignal[signal]
		for _, target := range rule.Series {
			for _, d := range target.ReceiverIncreases() {
				p := inspectWindow{d.From, d.Through}
				if !target.MatchesCollector(verified[p]) {
					continue
				}
				if contexts == nil {
					contexts = make(map[inspectWindow]*receiverQueueContext)
					bySignal[signal] = contexts
				}
				c := contexts[p]
				if c == nil {
					c = &receiverQueueContext{inspectWindow: p, Signal: signal}
					contexts[p] = c
				}
				c.Refusals = append(c.Refusals, contextRefusal{Rule: rule.ID, Scope: rule.Scope, Component: target.Component,
					Series: target.Label, Unit: rule.Units, Delta: d.Delta,
					componentName: validComponentName(target.ComponentID(names, rule.Scope, d))})
			}
		}
	}
	return bySignal
}

func contextualRSS(groups []metrics.OverviewGroup, verified map[inspectWindow]metrics.CollectorWindow) map[inspectWindow]*rssQueueContext {
	contexts := make(map[inspectWindow]*rssQueueContext)
	for _, group := range groups {
		if group.Kind != metrics.ProcessRSS {
			continue
		}
		for i, series := range group.Series {
			run := series.RSSGrowth()
			if run == nil {
				continue
			}
			for _, pair := range series.Windows {
				// Reuse the adjacent measurements in the displayed RSS run;
				// a wider net increase does not imply growth on this pair.
				p := queuePairWindow(pair)
				if pair.Value > 0 && !p.From.Before(run.From.At) && series.MatchesCollector(verified[p]) {
					contexts[p] = &rssQueueContext{inspectWindow: p, RSS: contextRSS{"instance", overviewSeriesLabel(i), pair.Value}}
				}
			}
		}
	}
	return contexts
}

func writeTerminalQueueContext(out io.Writer, context *queueContext) {
	if context == nil {
		return
	}
	fmt.Fprintln(out, "\nCO-TEMPORAL QUEUE CONTEXT (same observed Collector; timing only)")
	for _, c := range context.ReceiverRefusals {
		fmt.Fprintf(out, "  Receiver refusals during queue pressure [%s]; %s.\n", c.Signal, terminalWindow(c.inspectWindow))
		for _, r := range c.Refusals {
			fmt.Fprintf(out, "    %s (receiver scope; rule-local %s): %s %s refused.\n", r.Rule,
				contextReceiverLabel(r), terminalNumber(r.Delta), humanCodes([]string{r.Unit}))
		}
		for _, q := range c.Pressure {
			w := q.Window
			occupancy := terminalPercent(100 * (w.MinSize / w.Capacity))
			if w.MinSize != w.MaxSize {
				occupancy += "–" + terminalPercent(100*(w.MaxSize/w.Capacity))
			}
			fmt.Fprintf(out, "    %s (exporter scope): %s occupied at %d observations; %s.\n",
				q.terminalLabel(), occupancy, w.Observations, terminalWindow(inspectWindow{w.From, w.Through}))
		}
		fmt.Fprintln(out, "    Next: Check receiver errors and exporter downstream responsiveness separately.")
	}
	for _, c := range context.ProcessRSS {
		fmt.Fprintf(out, "  Process RSS and queues grew; %s.\n", terminalWindow(c.inspectWindow))
		fmt.Fprintf(out, "    RSS %s (instance scope): %s.\n", c.RSS.Series, terminalSignedResource(c.RSS.ChangeBytes, "bytes"))
		for _, q := range c.Growth {
			fmt.Fprintf(out, "    %s [%s] (exporter scope): %s net queue units/s.\n",
				q.terminalLabel(), q.Signal, terminalSigned(q.NetRate))
		}
		fmt.Fprintln(out, "    Next: Check whether RSS keeps rising across later samples; review queue trends and downstream throughput separately.")
	}
	fmt.Fprintln(out, "  Timing does not establish a receiver-to-exporter path, component memory use, cause, or loss.")
}

func contextReceiverLabel(r contextRefusal) string {
	label := r.Series
	if r.Component != "" {
		label = r.Component + " " + label
	}
	return withComponentName(label, r.componentName)
}
