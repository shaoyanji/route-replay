## What changed

<!-- One paragraph. What behaviour is different, and why. -->

## Checklist

- [ ] `make all` passes (vet, test, build)
- [ ] `gofmt -l .` prints nothing
- [ ] If I changed the score, I updated `Composite`, the formula block in
      `internal/report/report.go`, the formula in `README.md`, and
      `TestDemoScoresAreStable` — all four
- [ ] If I added a strategy, it is deterministic on the intent and does not
      mutate shared state between calls
- [ ] New behaviour has a test named after the behaviour

## Notes for the reviewer

<!-- Anything that is a deliberate tradeoff, or a number that moved on purpose. -->
