# Architecture

The harness is five small packages with a one-way dependency graph. This page
explains what each one owns and why the boundaries are where they are.

```
cmd/routereplay ──► internal/replay ──► internal/router
        │                   ▲
        ├──► internal/score ┘
        ├──► internal/diff ──► internal/score
        ├──► internal/report ─► internal/score
        ├──► internal/strategies ─► internal/router
        └──► internal/version

pkg/routereplay ──► (re-exports internal/*)
```

## internal/router — the contract

The only package a submission has to understand. It defines `Token`, `Amount`,
`Intent`, `Quote` and the `Strategy` interface.

Two decisions live here and nowhere else:

**Amounts are decimal strings.** `Amount.Units` is a string, and `Amount.Big()`
parses it into a `big.Int`. A 1e18-wei amount does not survive a JSON float
round trip, so the type makes the lossy path impossible rather than discouraged.
`Amount.Float()` exists for display and scoring, and its doc comment says so.

**`Token.Key()` is chain-qualified.** The same address on two chains is two
different assets. Keying by address alone is the classic cross-chain bug, and
`Intent.Validate` uses `Key()` to catch a self-swap, so the bug cannot reach the
replay driver.

`Strategy` is one method wide on purpose. A wider interface would let the
harness ask a router questions it should not be able to answer (what is your
best route? how confident are you?) and would make the harness a router.

## internal/replay — determinism

Loading, validation, and the replay driver.

`Dataset.Sorted()` returns intents ordered by `(timestamp, id)`. This is the
whole determinism story in one function: replay order does not depend on how the
JSON file happened to be written, so two people with the same intents get the
same order and therefore the same score. `Sorted()` copies before sorting, so
calling it twice does not mutate the dataset — there is a test for that.

`Run` is a plain sequential loop. No goroutines, no channels, no worker pool.
Concurrency here would buy microseconds and cost reproducibility, which is the
wrong trade for a benchmark.

An error from `Quote` is captured as a `Result.Error` rather than aborting the
run. One broken intent should not hide the other 999.

## internal/score — the formula

Turns `[]replay.Result` into a `Metrics`, and `Metrics` into a number.

The package imports `replay` only for the `Result` type. It does not know how
results were produced, which is what lets you score a hand-built slice of
results in a test without a dataset.

`Composite` is a pure function of `Metrics`. That is deliberate: the formula is
the product, so it should be testable in isolation, and it is — see
`TestCompositePerfectScore`, `TestCompositeFloor`, `TestCompositeSaturates`.

`BuildLeaderboard` takes a `map[string][]replay.Result` and sorts by score, then
by name. The name tiebreak matters: Go map iteration is randomised, so without
it a leaderboard with tied scores would reorder between runs and the report
would not be reproducible.

## internal/diff — regression mode

Compares two `Leaderboard`s keyed by strategy name. It knows nothing about
datasets or replay; it is a pure function over two scorecards.

The interesting rule is that a *new* MinOut violation is a regression even if
the score went up. That is the whole reason diff exists as a separate package
rather than a flag on the leaderboard: a leaderboard ranks, a diff gates, and
the two want different rules.

## internal/report — rendering

Markdown and JSON out, JSON in. `Parse` is what makes `diff` possible: a
scorecard is a file you can commit and compare against next week's.

Rendering is deliberately dumb. No templating engine, no colour codes, no
terminal-width detection. A report is a string, so it can be diffed in git and
pasted into a PR.

## internal/strategies — baselines

Five reference routers. They exist so the harness has something to score out of
the box, and so a submission has a number to beat.

They are simple on purpose. `Naive` quotes exactly MinOut. `Slippage` quotes 50
bps below it. If the reference implementations were clever, the harness would
look like it was built to flatter its author — and the disqualification path
would never be exercised.

`Flaky` is deterministic on the intent id, not on call order: it sums the bytes
of the id and fails when the sum is divisible by N. A flaky router that failed
on call order would make the whole harness non-reproducible.

## internal/version — build metadata

Three variables, overridden with `-ldflags` at release time. A published score
should be traceable to a commit, and this is the cheapest way to make that true.

## pkg/routereplay — the public surface

Type aliases and function values over `internal/*`. Nothing else.

Go's `internal/` rule means a third-party submission cannot import the harness's
internals, which is correct: they are free to change. This package is the
promise that the surface a submission uses will not. Because it is aliases
rather than wrappers, there is no conversion cost and no drift between the two.

## cmd/routereplay — the CLI

Flag parsing, file writing, and the demo fixture. No logic that belongs in a
package: if a function here is worth testing on its own, it probably belongs
somewhere else.

The one exception is `selectStrategies`, which is tested directly because
filtering by name is user-facing behaviour with an error message attached.

## Testing strategy

- **Table-driven** where the cases are data: `bpsBetween`, `applyBps`,
  `Intent.Validate`.
- **One behaviour per test** where they are not: the diff statuses, the
  disqualification rule.
- **Pinned numbers** for the demo leaderboard (`TestDemoScoresAreStable`). A
  scoring change that moves those numbers has to say so out loud.
- **Reproducibility tests** that run the same thing twice and compare
  (`TestRunIsReproducible`, `TestScoreAllIsReproducible`,
  `TestSortedIsDeterministic`). These are the tests that protect the product
  claim.
- **Public API tests** in `pkg/routereplay_test`, importing the module the way a
  third party would, so a broken re-export fails a test rather than a user.
