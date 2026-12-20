package cli

import (
	"errors"
	"flag"
	"math"
	"strconv"
	"strings"

	"github.com/mvaldes14/otel-lens/internal/report"
)

func registerProcessBudgetFlags(flags *flag.FlagSet, budgets *report.ProcessBudgets) {
	flags.Func("process-cpu-budget-cores", "user-supplied budget for one Collector process (positive finite decimal cores)", func(raw string) error {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || strings.ContainsAny(raw, "xX_") || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return errors.New("expected positive finite decimal cores")
		}
		budgets.CPUCores = v
		return nil
	})
	flags.Func("process-memory-budget-bytes", "user-supplied RSS budget for one Collector process (positive whole bytes)", func(raw string) error {
		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || v == 0 {
			return errors.New("expected positive whole bytes")
		}
		budgets.MemoryBytes = v
		return nil
	})
}
