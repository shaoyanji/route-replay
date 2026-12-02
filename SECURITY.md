# Security policy

## Scope

`route-replay` is an offline measurement harness. It reads a JSON dataset,
calls a strategy's `Quote` method, and writes a report. It does not connect to a
chain, hold keys, sign transactions, or send anything over the network. There is
no custody and no execution path to attack.

That narrows the threat model to three things:

- **Malicious dataset.** A crafted dataset could try to exhaust memory with a
  huge `intents` array or a pathological amount string. `Load` validates
  structure and rejects non-integer amounts; it does not cap dataset size. Run
  untrusted datasets in a container with a memory limit.
- **Malicious strategy.** A submitted router is arbitrary Go code compiled into
  the harness. It can panic, loop forever, or allocate without bound. Treat a
  submission like any other dependency: read it before you run it.
- **Report injection.** Strategy names and dataset names are written into
  markdown unescaped. A name containing `|` or a newline can break the table.
  This is a display bug, not a vulnerability, but do not render reports from
  untrusted sources without escaping.

## Reporting

Open a private security advisory on the repository, or email the maintainer
listed in `go.mod`. Please do not open a public issue for a vulnerability.

## Supported versions

The latest tagged release receives fixes. Pre-1.0, that means the newest minor
version only.
