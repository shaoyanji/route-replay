# Contributing

Thanks for looking. This is a small harness with a narrow job: score a routing
strategy on fixed historical inputs, reproducibly. Changes that make the score
depend on anything but the intents are out of scope by definition.

## Getting set up

Requires Go 1.23+.

```sh
git clone https://github.com/shaoyanji/route-replay
cd route-replay
make test        # go test ./...
make vet         # go vet ./...
make demo        # build and run the built-in fixture
```

`make all` runs vet, test and build in that order, which is what CI does.

## The rules that are not negotiable

1. **Determinism.** The same dataset must produce the same score on every
   machine, every run. No wall-clock reads, no randomness, no map iteration in
   a path that affects output, no concurrency that can reorder results. If a
   test is flaky, the bug is in the code, not the test.
2. **Neutrality.** A metric is defined against the intent, never against the
   other strategies. If your change makes one submission's score move because
   another submission exists, it is the wrong change.
3. **Correctness outranks quality.** A quote below the intent's MinOut reverts
   on chain. It hard-zeroes the score and no amount of surplus, latency or fee
   can buy it back. Do not add a "partial credit" path for violations.
4. **Amounts are strings.** Integer amounts in the token's smallest unit, held
   as decimal strings. Never a float. A harness that loses precision in its
   inputs cannot be trusted with its outputs.

## Changing the score

The formula is the product. If you change a weight or a saturation point:

- update `Composite` in `internal/score/score.go`,
- update the formula block in `internal/report/report.go` (the report prints it),
- update the formula block in `README.md`,
- update `TestDemoScoresAreStable` in `cmd/routereplay/main_test.go` with the
  new numbers, and say in the commit message why the numbers moved.

A scoring change that does not touch all four is incomplete.

## Adding a reference strategy

Reference strategies exist so a submission has a baseline to beat, and so the
report exercises every path (fill, error, disqualification). They are
deliberately simple: a clever reference implementation makes the harness look
like it was built to flatter its author.

Add it to `internal/strategies/strategies.go`, include it in `All()`, and add a
test that pins what it is supposed to do.

## Adding a test

Table-driven where the cases are data, one behaviour per test where they are
not. Name the test after the behaviour, not the function: `TestMinOutViolation
ZeroesScore` says what broke when it fails; `TestComposite2` does not.

## Submitting

Open a PR. CI runs `go vet`, `go test -race`, a build, a dataset validation and
the demo. All five have to pass. If you are adding a router rather than changing
the harness, put it under `examples/` and leave the reference strategies alone.
