package score

import (
	"fmt"
	"testing"

	"github.com/shaoyanji/route-replay/internal/replay"
	"github.com/shaoyanji/route-replay/internal/router"
)

// benchResults builds n filled results with a fixed surplus, so the benchmark
// measures scoring rather than routing.
func benchResults(n int) []replay.Result {
	out := make([]replay.Result, n)
	for i := range out {
		out[i] = replay.Result{
			Intent: router.Intent{
				ID:     fmt.Sprintf("i-%06d", i),
				MinOut: router.Amount{Units: "1000000000000000000"},
			},
			Quote: router.Quote{
				IntentID:  fmt.Sprintf("i-%06d", i),
				AmountOut: router.Amount{Units: "1060000000000000000"},
				GasUnits:  250_000,
				LatencyMs: uint64(300 + i%400),
				FeeBps:    25,
				Filled:    true,
			},
		}
	}
	return out
}

func BenchmarkCompute(b *testing.B) {
	for _, size := range []int{100, 1_000, 10_000} {
		b.Run(fmt.Sprintf("results=%d", size), func(b *testing.B) {
			rs := benchResults(size)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				Compute("bench", rs)
			}
		})
	}
}

func BenchmarkComposite(b *testing.B) {
	m := Metrics{
		Intents: 1000, Filled: 1000, FillRate: 1,
		SurplusBps: 60, LatencyMsP50: 400, MeanFeeBps: 25, MeanGasUnits: 250_000,
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Composite(m)
	}
}
