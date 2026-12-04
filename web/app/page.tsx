import Link from "next/link";
import { CodeBlock } from "@/components/code-block";
import { PricingCards } from "@/components/pricing-cards";
import { ReportFrame } from "@/components/report-frame";
import { ButtonLink, Container, SectionHeading } from "@/components/ui";
import { codeBlocks, readRepoFile, section } from "@/lib/docs";
import { fmtScore } from "@/lib/format";
import { LEADERBOARDS, SAMPLE_DATASET_ID } from "@/lib/mock/fixtures";
import { SATURATION, WEIGHTS } from "@/lib/score";

const STRATEGY_NOTES: Record<string, string> = {
  naive: "Quotes exactly MinOut, no optimisation. The floor.",
  greedy: "Adds a fixed surplus, better latency, higher fee.",
  split: "Routes through two venues plus a bridge. Best surplus, most gas.",
  flaky: "Errors on every Nth intent, so the error path is exercised.",
  slippage: "Quotes 50 bps below MinOut, so the disqualification path is visible.",
};

const REFERENCE_ORDER = ["naive", "greedy", "split", "flaky", "slippage"];

export default function Home() {
  const board = LEADERBOARDS[SAMPLE_DATASET_ID];
  const scoring = readRepoFile("docs/scoring.md");
  const [compositeBlock] = codeBlocks(section(scoring, "The composite"));
  const [disqualifyBlock] = codeBlocks(section(scoring, "The disqualification rule"));
  const readme = readRepoFile("README.md");
  const [goSnippet] = codeBlocks(section(readme, "Submitting a router"));

  const weights = [
    { label: "Fill rate", w: WEIGHTS.fill, note: "the primary job" },
    { label: "Surplus", w: WEIGHTS.surplus, note: `saturates at ${SATURATION.surplusBps} bps` },
    { label: "Latency", w: WEIGHTS.latency, note: `saturates at ${SATURATION.latencyMs} ms` },
    { label: "Fee", w: WEIGHTS.fee, note: `saturates at ${SATURATION.feeBps} bps` },
    { label: "Gas", w: WEIGHTS.gas, note: "saturates at 500k units" },
  ];

  return (
    <>
      <section aria-labelledby="hero" className="border-b border-line">
        <Container className="grid grid-cols-1 gap-12 pb-16 pt-14 sm:pt-20 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] lg:items-center lg:gap-10 lg:pb-24">
          <div className="space-y-6">
            <p className="font-mono text-xs uppercase tracking-wider text-faint">Replay harness for cross-chain swap routing</p>
            <h1 id="hero" className="text-4xl font-semibold leading-[1.05] tracking-tight text-balance sm:text-5xl">
              Score cross-chain routes on history, not vibes.
            </h1>
            <p className="max-w-xl text-lg text-pretty text-muted">
              route-replay replays real swap intents through your router and scores fill rate, surplus over MinOut, latency, fee and gas with one printed
              formula. Quote below a user&apos;s MinOut once and the score is zero.
            </p>
            <div className="flex flex-wrap gap-3">
              <ButtonLink href="/leaderboards">See the leaderboards</ButtonLink>
              <ButtonLink href="/submit" variant="secondary">
                Submit a router
              </ButtonLink>
            </div>
          </div>
          <ReportFrame board={board} command="$ routereplay run --dataset testdata/intents.json" />
        </Container>
      </section>

      <section aria-labelledby="why" className="border-b border-line py-20">
        <Container className="space-y-10">
          <SectionHeading id="why" eyebrow="Why a neutral harness" title="Every router wins its own benchmark. That proves nothing.">
            <p>
              Routing challenges are judged on measured performance, but every team measures itself. route-replay fixes the inputs and the formula, so a score
              means the same thing for every submission.
            </p>
          </SectionHeading>
          <ol className="grid gap-px overflow-hidden rounded-lg border border-line bg-line md:grid-cols-3">
            {[
              ["The dataset is fixed.", "Same intents, same order, every run. Replay order is sorted by timestamp then id, so it does not depend on how the file was written."],
              ["Metrics are defined against the intent.", "Not against the other strategies. Your score does not move because someone else submitted, so it is a number you can actually optimise against."],
              ["The formula is printed in the report.", "If you disagree with a ranking, you can see exactly which term to argue with. No hidden weights, no judging panel."],
            ].map(([title, body], i) => (
              <li key={title} className="space-y-2 bg-surface p-6">
                <p className="font-mono text-xs text-faint">0{i + 1}</p>
                <h3 className="font-semibold">{title}</h3>
                <p className="text-sm text-muted">{body}</p>
              </li>
            ))}
          </ol>
        </Container>
      </section>

      <section aria-labelledby="score" className="border-b border-line py-20">
        <Container className="grid grid-cols-1 gap-12 lg:grid-cols-2">
          <div className="space-y-6">
            <SectionHeading id="score" eyebrow="The score" title="Five terms, one gate, printed on every scorecard." />
            <div className="space-y-4 text-pretty text-muted">
              <p>
                A score is out of 100. <strong className="text-fg">{WEIGHTS.fill} points</strong> go to fill rate, because a route you did not find is worth
                nothing. <strong className="text-fg">{WEIGHTS.surplus}</strong> go to surplus over MinOut, saturating at {SATURATION.surplusBps} bps.{" "}
                <strong className="text-fg">{WEIGHTS.latency}</strong>, <strong className="text-fg">{WEIGHTS.fee}</strong> and{" "}
                <strong className="text-fg">{WEIGHTS.gas}</strong> go to p50 latency, mean fee and mean gas, where lower is better.
              </p>
              <p>
                Those last three are multiplied by fill rate. Being fast and cheap on trades you never filled is not a quality: a strategy that fills nothing
                scores zero, not thirty.
              </p>
              <p>
                <strong className="text-bad">A single MinOut violation hard-zeroes the score.</strong> A quote below the user&apos;s floor reverts on chain.
                That is a correctness failure, not a quality one, so it is a gate in front of the sum rather than a term inside it.
              </p>
            </div>
            <div aria-label="Weight of each term" className="space-y-2">
              <div aria-hidden="true" className="flex h-3 overflow-hidden rounded-sm">
                {weights.map((w, i) => (
                  <span key={w.label} style={{ width: `${w.w}%`, opacity: 1 - i * 0.17 }} className="border-r border-bg bg-fg last:border-0" />
                ))}
              </div>
              <dl className="grid grid-cols-2 gap-x-6 gap-y-2 text-sm sm:grid-cols-3">
                {weights.map((w) => (
                  <div key={w.label}>
                    <dt className="text-muted">{w.label}</dt>
                    <dd>
                      <span className="num font-mono font-semibold">{w.w}</span> <span className="text-xs text-faint">{w.note}</span>
                    </dd>
                  </div>
                ))}
                <div>
                  <dt className="text-bad">MinOut violation</dt>
                  <dd className="font-mono font-semibold text-bad">score = 0</dd>
                </div>
              </dl>
            </div>
          </div>
          <div className="space-y-4">
            <CodeBlock label="docs/scoring.md: the composite" code={`${compositeBlock}\n\nsaturate(x, limit) = clamp(x / limit, 0, 1)`} />
            <CodeBlock label="docs/scoring.md: the gate" code={disqualifyBlock} />
            <p className="text-sm text-muted">
              Clamped to [0, 100] and rounded to two decimals.{" "}
              <Link href="/docs/scoring" className="text-accent underline underline-offset-4">
                Why each weight is what it is →
              </Link>
            </p>
          </div>
        </Container>
      </section>

      <section aria-labelledby="reference" className="border-b border-line py-20">
        <Container className="space-y-8">
          <SectionHeading id="reference" eyebrow="Reference strategies" title="Five baselines ship with the harness. Beat them.">
            <p>Deliberately simple. A reference implementation that was clever would make the harness look like it was built to flatter its author.</p>
          </SectionHeading>
          <div role="region" aria-label="Reference strategies" tabIndex={0} className="relative overflow-x-auto rounded-lg border border-line bg-surface">
            <table className="w-full min-w-[560px] text-sm">
              <caption className="sr-only">Reference strategies and their scores on the sample dataset</caption>
              <thead>
                <tr className="border-b border-line text-left text-xs uppercase tracking-wider text-faint">
                  <th scope="col" className="px-4 py-2.5 font-medium">Strategy</th>
                  <th scope="col" className="px-4 py-2.5 font-medium">What it does</th>
                  <th scope="col" className="px-4 py-2.5 text-right font-medium">Demo score</th>
                </tr>
              </thead>
              <tbody>
                {REFERENCE_ORDER.map((name) => {
                  const e = board.ranked.find((r) => r.strategy === name)!;
                  const dq = e.min_out_violations > 0;
                  return (
                    <tr key={name} className="border-b border-line last:border-0">
                      <th scope="row" className="px-4 py-3 text-left font-mono font-medium">
                        <Link href={`/strategies/${name}`} className="underline-offset-4 hover:underline">
                          {name}
                        </Link>
                      </th>
                      <td className="px-4 py-3 text-muted">{STRATEGY_NOTES[name]}</td>
                      <td className={`num px-4 py-3 text-right font-mono font-semibold ${dq ? "text-bad" : ""}`}>
                        {fmtScore(e.score)}
                        {dq && <span className="ml-2 text-xs font-normal">disqualified</span>}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </Container>
      </section>

      <section aria-labelledby="quickstart" className="border-b border-line py-20">
        <Container className="grid grid-cols-1 gap-10 lg:grid-cols-2">
          <div className="space-y-6">
            <SectionHeading id="quickstart" eyebrow="Quickstart" title="Score a router in three commands.">
              <p>Go 1.23+, no services, no accounts. The CLI is the same harness that scores the hosted leaderboard.</p>
            </SectionHeading>
            <CodeBlock
              label="shell"
              code={[
                "go install github.com/shaoyanji/route-replay/cmd/routereplay@latest",
                "",
                "# score every reference strategy against the sample dataset",
                "routereplay run --dataset testdata/intents.json --out report.md --json report.json",
                "",
                "# fail CI when a change makes anything worse",
                "routereplay diff --base base.json --head head.json --fail-on-regression",
              ].join("\n")}
            />
          </div>
          <div className="space-y-4 lg:pt-[4.5rem]">
            <CodeBlock label="myrouter.go" code={goSnippet} />
            <p className="text-sm text-muted">
              Implement <code className="font-mono text-fg">Name()</code> and <code className="font-mono text-fg">Quote()</code>. Quote must be
              deterministic on the intent and must not mutate shared state.{" "}
              <Link href="/docs/submitting" className="text-accent underline underline-offset-4">
                Submission rules →
              </Link>
            </p>
          </div>
        </Container>
      </section>

      <section aria-labelledby="pricing" className="py-20">
        <Container className="space-y-10">
          <SectionHeading id="pricing" eyebrow="Pricing" title="The formula is free. Private flow and CI gates are not.">
            <p>
              Every tier gets the same harness and the same score. You pay for private datasets, run volume and running it inside your own perimeter.{" "}
              <Link href="/pricing" className="text-accent underline underline-offset-4">
                Compare plans →
              </Link>
            </p>
          </SectionHeading>
          <PricingCards />
        </Container>
      </section>
    </>
  );
}
