# Dataset provenance

A score is only as good as the flow it was measured on. This page is the
convention for saying where a dataset came from, so a published number can be
traced back to real trades.

## What the format records today

```json
{
  "name": "synthetic Uniswap v3 example: WETH/USDC, 2026-11-24 to 2026-11-30",
  "description": "Synthetic WETH-to-USDC intents above 1 WETH, modeled on the 0.05% pool.",
  "chain": "ethereum",
  "from": 1795478400,
  "to": 1796083200,
  "intents": [
    {
      "id": "example-001",
      "timestamp": 1795536000,
      "token_in": { "symbol": "WETH", "address": "0xC02a", "chain": "ethereum", "decimals": 18 },
      "token_out": { "symbol": "USDC", "address": "0xA0b8", "chain": "ethereum", "decimals": 6 },
      "amount_in": { "token": { "symbol": "WETH", "address": "0xC02a", "chain": "ethereum", "decimals": 18 }, "units": "2000000000000000000" },
      "min_out": { "token": { "symbol": "USDC", "address": "0xA0b8", "chain": "ethereum", "decimals": 6 }, "units": "5000000000" },
      "chain": "ethereum"
    }
  ]
}
```

`from` and `to` are Unix seconds. The example window starts at midnight UTC on
November 24, 2026 and ends at midnight UTC on December 1, after all of November
30. The intent is dated November 24 at 16:00 UTC. A replay dataset must contain
at least one intent; use `routereplay validate --dataset <file>` to check it.

`name`, `description`, `chain`, `from` and `to` are provenance. They do not
affect the score, but they are what makes the score meaningful: "77.13" means
nothing without "on which flow, over which window". Validation does not check
the window against the intent timestamps, so check those dates when publishing.

## The convention

Write `name` as `<source>: <pairs>, <window>`. Write `description` as the filter
that produced the intents, in one sentence, including any threshold. If a
reviewer cannot re-run your query from the description, it is not specific
enough.

## What is not recorded yet

The format has no structured `source` block for the exact query, block range or
commit that produced the dataset. Until that [roadmap item](../ROADMAP.md)
lands, put those details in `description` as text.

## Synthetic datasets

The committed `testdata/intents.json` is synthetic. It is labelled as such in
its own `description` field, and its numbers are not market data. Any dataset
used to publish a score must say whether it is real or synthetic, in the
description, in the first sentence.
