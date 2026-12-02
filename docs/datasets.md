# Dataset provenance

A score is only as good as the flow it was measured on. This page is the
convention for saying where a dataset came from, so a published number can be
traced back to real trades.

## What the format records today

```json
{
  "name": "uniswap-v3: WETH/USDC, 2026-11-24 to 2026-11-30",
  "description": "Swaps above 1 ETH routed through the 0.05% pool.",
  "chain": "ethereum",
  "from": 1763942400,
  "to": 1764547200,
  "intents": []
}
```

`name`, `description`, `chain`, `from` and `to` are provenance. They do not
affect the score, but they are what makes the score meaningful: "77.13" means
nothing without "on which flow, over which window".

## The convention

Write `name` as `<source>: <pairs>, <window>`. Write `description` as the filter
that produced the intents, in one sentence, including any threshold. If a
reviewer cannot re-run your query from the description, it is not specific
enough.

## What is not recorded yet

v0.0.1 has no `source` block, so a dataset cannot name the exact query, block
range or commit that produced it. That is v0.1.0's job (see ROADMAP), and until
it lands, put the query in `description` as text.

## Synthetic datasets

The committed `testdata/intents.json` is synthetic. It is labelled as such in
its own `description` field, and its numbers are not market data. Any dataset
used to publish a score must say whether it is real or synthetic, in the
description, in the first sentence.
