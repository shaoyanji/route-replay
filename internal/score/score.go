// Package score turns replay results into a scorecard.
//
// Every metric here is defined in terms of the intent itself, not in terms of
// the other strategies. That matters: a leaderboard where your score depends on
// who else submitted is a leaderboard you cannot optimise against. The only
// cross-strategy number is the best-achieved output per intent, which is
// reported separately as a gap and never folded into the score.
package score

import (
	"fmt"
	"math"
	"math/big"
	"sort"

	"github.com/shaoyanji/route-replay/internal/replay"
)

// Metrics is one strategy's scorecard over a dataset.
type Metrics struct {
	Strategy string `json:"strategy"`

	Intents int `json:"intents"`
	Filled  int `json:"filled"`
	Errored int `json:"errored"`

	// FillRate is Filled / Intents, in [0, 1].
	FillRate float64 `json:"fill_rate"`

	// MinOutViolations counts quotes that promised less than the intent's
	// MinOut. A single violation means the route would have reverted on chain,
	// so this is a correctness failure, not a quality one.
	MinOutViolations int `json:"min_out_violations"`

	// SurplusBps is the mean improvement over MinOut across filled intents,
	// in basis points. Positive means the router beat the user's floor.
	SurplusBps float64 `json:"surplus_bps"`

	// ShortfallBps is the mean amount by which filled intents fell short of
	// MinOut, in basis points. Non-zero only when MinOutViolations > 0.
	ShortfallBps float64 `json:"shortfall_bps"`

	// LatencyMsP50 and LatencyMsP95 are the latency distribution.
	LatencyMsP50 uint64 `json:"latency_ms_p50"`
	LatencyMsP95 uint64 `json:"latency_ms_p95"`

	// MeanGasUnits is the mean gas estimate across filled intents.
	MeanGasUnits float64 `json:"mean_gas_units"`

	// MeanFeeBps is the mean fee across filled intents.
	MeanFeeBps float64 `json:"mean_fee_bps"`

	// Score is the composite, in [0, 100]. See Composite for the formula.
	Score float64 `json:"score"`
}

// Compute builds a scorecard from one strategy's results.
func Compute(strategy string, results []replay.Result) Metrics {
	m := Metrics{Strategy: strategy, Intents: len(results)}
	if len(results) == 0 {
		return m
	}

	var surplusSum, shortfallSum float64
	var surplusCount int
	var latencies []uint64
	var gasSum, feeSum float64

	for _, r := range results {
		if r.Error != "" {
			m.Errored++
			continue
		}
		if !r.Quote.Filled {
			continue
		}

		out, err := r.Quote.AmountOut.Big()
		if err != nil {
			m.Errored++
			continue
		}
		minOut, err := r.Intent.MinOut.Big()
		if err != nil {
			m.Errored++
			continue
		}

		m.Filled++

		bps := bpsBetween(out, minOut)
		if bps < 0 {
			m.MinOutViolations++
			shortfallSum += -bps
		} else {
			surplusSum += bps
			surplusCount++
		}

		latencies = append(latencies, r.Quote.LatencyMs)
		gasSum += float64(r.Quote.GasUnits)
		feeSum += float64(r.Quote.FeeBps)
	}

	m.FillRate = float64(m.Filled) / float64(m.Intents)
	if surplusCount > 0 {
		m.SurplusBps = surplusSum / float64(surplusCount)
	}
	if m.MinOutViolations > 0 {
		m.ShortfallBps = shortfallSum / float64(m.MinOutViolations)
	}
	if len(latencies) > 0 {
		m.LatencyMsP50 = percentile(latencies, 0.50)
		m.LatencyMsP95 = percentile(latencies, 0.95)
		m.MeanGasUnits = gasSum / float64(len(latencies))
		m.MeanFeeBps = feeSum / float64(len(latencies))
	}

	m.Score = Composite(m)
	return m
}

// Composite folds the metrics into one number in [0, 100].
//
//	40 × fill rate
//	30 × surplus, saturating at 100 bps
//	15 × latency, saturating at 2000 ms (lower is better)
//	10 × fee, saturating at 100 bps (lower is better)
//	 5 × gas, saturating at 500k units (lower is better)
//
// The quality bands (latency, fee, gas) are scaled by the fill rate, because
// being fast and cheap on trades you never filled is not a quality. A strategy
// that fills nothing scores zero, not thirty.
//
// A single MinOut violation hard-zeroes the score: a route that reverts on
// chain is not a route, however good its other numbers look.
func Composite(m Metrics) float64 {
	if m.MinOutViolations > 0 || m.Intents == 0 || m.Filled == 0 {
		return 0
	}

	fill := 40 * m.FillRate
	surplus := 30 * saturate(m.SurplusBps, 100)
	quality := m.FillRate * (15*(1-saturate(float64(m.LatencyMsP50), 2000)) +
		10*(1-saturate(m.MeanFeeBps, 100)) +
		5*(1-saturate(m.MeanGasUnits, 500_000)))

	total := fill + surplus + quality
	if total > 100 {
		total = 100
	}
	return math.Round(total*100) / 100
}

// saturate maps x into [0, 1], reaching 1 at limit.
func saturate(x, limit float64) float64 {
	if limit <= 0 {
		return 0
	}
	v := x / limit
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// bpsBetween returns (a-b)/b in basis points, as a float.
func bpsBetween(a, b *big.Int) float64 {
	if b.Sign() == 0 {
		return 0
	}
	diff := new(big.Int).Sub(a, b)
	f := new(big.Float).SetInt(diff)
	base := new(big.Float).SetInt(b)
	ratio, _ := new(big.Float).Quo(f, base).Float64()
	return ratio * 10_000
}

// percentile returns the p-quantile of values using nearest-rank.
func percentile(values []uint64, p float64) uint64 {
	if len(values) == 0 {
		return 0
	}
	sorted := make([]uint64, len(values))
	copy(sorted, values)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	idx := int(math.Ceil(p*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

// Leaderboard is a ranked set of scorecards.
type Leaderboard struct {
	Dataset string    `json:"dataset"`
	Intents int       `json:"intents"`
	Ranked  []Metrics `json:"ranked"`
}

// BuildLeaderboard scores several strategies and ranks them by composite score.
func BuildLeaderboard(dataset string, results map[string][]replay.Result) Leaderboard {
	lb := Leaderboard{Dataset: dataset}
	for name, rs := range results {
		if len(rs) > lb.Intents {
			lb.Intents = len(rs)
		}
		lb.Ranked = append(lb.Ranked, Compute(name, rs))
	}
	sort.SliceStable(lb.Ranked, func(i, j int) bool {
		if lb.Ranked[i].Score != lb.Ranked[j].Score {
			return lb.Ranked[i].Score > lb.Ranked[j].Score
		}
		return lb.Ranked[i].Strategy < lb.Ranked[j].Strategy
	})
	return lb
}

// Rank returns the 1-based position of a strategy, or 0 if absent.
func (lb Leaderboard) Rank(strategy string) int {
	for i, m := range lb.Ranked {
		if m.Strategy == strategy {
			return i + 1
		}
	}
	return 0
}

// String renders a scorecard as one aligned line.
func (m Metrics) String() string {
	return fmt.Sprintf("%-20s score %6.2f  fill %5.1f%%  surplus %+7.1fbps  p50 %5dms  fee %5.1fbps  gas %7.0f",
		m.Strategy, m.Score, m.FillRate*100, m.SurplusBps, m.LatencyMsP50, m.MeanFeeBps, m.MeanGasUnits)
}
