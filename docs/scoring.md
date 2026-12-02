# How the score works

This document is the long version of the formula in the README. If you are
arguing with a ranking, this is the page to argue with.

## The five metrics

Every metric is computed from one strategy's replay results. None of them look
at another strategy's numbers. That is deliberate: a score that moves because
someone else submitted is a score you cannot optimise against.

### 1. Fill rate

```
fill rate = filled intents / total intents
```

An intent counts as filled when the strategy returned a quote with `Filled:
true` and no error. An intent the strategy errored on counts as not filled.

Fill rate carries the largest weight (40) because a route you did not find is
worth nothing to the user, however good the route you did find was.

### 2. Surplus over MinOut

```
surplus bps = (amount_out − min_out) / min_out × 10 000
```

Averaged across filled intents that met or beat MinOut. Positive means the
router delivered more than the user's floor. This is the number that says
whether the router is actually finding better prices, or just clearing the bar.

Computed with `big.Int` and converted to a float only at the end, so a 1e18-wei
amount does not lose precision on the way through.

### 3. Latency

```
p50 latency = nearest-rank 50th percentile of latency_ms across filled intents
```

The median, not the mean. A router with one 30-second outlier and a fast typical
path is a different product from one that is uniformly slow, and the median
tells you which you have. p95 is reported alongside it in the JSON output for
anyone who cares about the tail.

### 4. Fee

```
mean fee bps = mean(fee_bps) across filled intents
```

What the router charges, in basis points of notional.

### 5. Gas

```
mean gas units = mean(gas_units) across filled intents
```

The router's own estimate of gas for the route. In v0.0.1 this is the number the
strategy reports, not a measured value; v0.2.0 replaces it with gas measured on
a fork (see ROADMAP).

## The composite

```
score = 40 × fill rate
      + 30 × saturate(surplus_bps, 100)
      + fill rate × ( 15 × (1 − saturate(p50_latency_ms, 2000))
                    + 10 × (1 − saturate(mean_fee_bps, 100))
                    +  5 × (1 − saturate(mean_gas_units, 500_000)) )
```

where

```
saturate(x, limit) = clamp(x / limit, 0, 1)
```

and the whole thing is clamped to [0, 100] and rounded to two decimals.

### Why the weights

| Term | Weight | Why |
| --- | --- | --- |
| Fill rate | 40 | The primary job. A route that does not exist cannot be good. |
| Surplus | 30 | The secondary job. Beating the user's floor is the product. |
| Latency | 15 | Matters, but a fast wrong answer is still wrong. |
| Fee | 10 | Real money, but small relative to surplus. |
| Gas | 5 | Real money, but the smallest term per trade. |

The split is roughly 70% "did you route well" and 30% "was it pleasant to use".
That matches how a user experiences a swap: they notice a bad fill immediately
and a slow fill as an annoyance.

### Why the quality bands scale with fill rate

The latency, fee and gas terms are multiplied by fill rate. A strategy that
fills half the flow and is instant on that half should not collect the full 30
quality points: it only delivered quality on half the trades. Without the
multiplier, a router could score 30 by filling nothing quickly, which is
absurd. With it, a strategy that fills nothing scores zero, not thirty.

### Why the saturation points

Each quality term saturates, so improving past a point stops paying. The limits
are set where further improvement stops being visible to a user:

- **100 bps surplus.** Ten times the typical 10 bps improvement a good aggregator
  finds. Past that you are not routing better, you are quoting a different market.
- **2000 ms latency.** Two seconds is roughly where a swap stops feeling
  instant and starts feeling like a page load.
- **100 bps fee.** One percent of notional. Past that the fee dominates the
  trade and the user would route around you.
- **500k gas.** A generous ceiling for a multi-hop route on mainnet.

Saturation is what keeps the score comparable across datasets: a router cannot
win by being pathological on one dimension, because the term stops growing.

## The disqualification rule

```
if any filled quote has amount_out < min_out: score = 0
```

MinOut is the user's slippage floor. A quote below it does not fill at a worse
price; it **reverts on chain**. The user pays gas and gets nothing. That is a
correctness failure, and correctness is not a term in a weighted sum — it is a
gate in front of one.

This is why the rule is a hard zero rather than a penalty:

- A penalty implies a tradeoff, and there is no amount of surplus that makes a
  reverted transaction acceptable.
- A hard zero is unambiguous. There is no "how much did it cost me" arithmetic
  to argue about.
- The report puts violators in their own section, above the formula, so a
  disqualified strategy cannot hide in row 5 of a table.

The shortfall is still reported (`mean shortfall bps`), because knowing how far
below the floor a router quoted is useful for debugging it. It just does not
buy back any score.

## What the score deliberately does not include

- **Cross-strategy comparison.** The best output any strategy achieved on an
  intent is a useful diagnostic, but folding it into the score would make your
  number depend on who else submitted.
- **Price impact modelling.** v0.0.1 scores the quote, not the market's reaction
  to it. A router that quotes a size the pool cannot absorb looks good here and
  fails on a fork. That is v0.2.0's job.
- **MEV and ordering.** Out of scope. This harness measures routing, not
  execution.
- **Uptime.** A strategy that errors is penalised through fill rate, not through
  a separate availability term.

## Reproducing a score

A score is reproducible when three things are fixed: the dataset, the strategy,
and the harness version.

```sh
routereplay run --dataset testdata/intents.json --json report.json
routereplay version
```

`report.json` records the dataset name and every metric; `routereplay version`
records the build. Together they are enough to re-run the same measurement and
get the same number, which is the only kind of score worth publishing.
