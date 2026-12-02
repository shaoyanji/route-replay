package replay

import (
	"fmt"
	"testing"

	"github.com/shaoyanji/route-replay/internal/router"
	"github.com/shaoyanji/route-replay/internal/strategies"
)

// benchDataset builds n synthetic intents in memory, so benchmarks do not
// depend on a file read.
func benchDataset(n int) *Dataset {
	usdc := router.Token{Symbol: "USDC", Address: "0xA0b8", Chain: "ethereum", Decimals: 6}
	weth := router.Token{Symbol: "WETH", Address: "0xC02a", Chain: "ethereum", Decimals: 18}

	intents := make([]router.Intent, n)
	for i := range intents {
		intents[i] = router.Intent{
			ID:        fmt.Sprintf("i-%06d", i),
			Timestamp: int64(1764000000 + i),
			Trader:    "0xTrader",
			TokenIn:   usdc,
			TokenOut:  weth,
			AmountIn:  router.Amount{Token: usdc, Units: "1000000000"},
			MinOut:    router.Amount{Token: weth, Units: "400000000000000"},
			Chain:     "ethereum",
		}
	}
	return &Dataset{Name: "bench", Intents: intents}
}

func BenchmarkRun(b *testing.B) {
	for _, size := range []int{100, 1_000, 10_000} {
		b.Run(fmt.Sprintf("intents=%d", size), func(b *testing.B) {
			d := benchDataset(size)
			s := strategies.Split{SurplusBps: 60}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				Run(d, s)
			}
		})
	}
}

func BenchmarkSorted(b *testing.B) {
	d := benchDataset(10_000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.Sorted()
	}
}
