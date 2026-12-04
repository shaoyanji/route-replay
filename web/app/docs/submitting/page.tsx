import type { Metadata } from "next";
import { Markdown } from "@/components/markdown";
import { ButtonLink } from "@/components/ui";
import { readRepoFile, section } from "@/lib/docs";

export const metadata: Metadata = { title: "Submitting a router" };

export default function SubmittingDoc() {
  const readme = readRepoFile("README.md");
  return (
    <div className="space-y-10">
      <Markdown source={`# Submitting a router\n\n${section(readme, "Submitting a router")}`} file="README.md" />
      <div className="md">
        <h2>Submitting to the hosted leaderboard</h2>
        <p>
          The hosted harness accepts the same code two ways. Point it at a <strong>git URL and a full 40-character commit SHA</strong>, or paste a single Go
          file. A branch name is not accepted: a score has to name the exact code that produced it.
        </p>
        <p>
          Before a run is scored, the harness replays a sample of intents twice and compares the quotes. A strategy that returns different output for the same
          intent fails the run instead of receiving a score.
        </p>
      </div>
      <ButtonLink href="/submit">Submit a router</ButtonLink>
    </div>
  );
}
