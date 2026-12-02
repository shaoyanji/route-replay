import type { Metadata } from "next";
import { Markdown } from "@/components/markdown";
import { readRepoFile } from "@/lib/docs";

export const metadata: Metadata = { title: "How the score works" };

export default function ScoringDoc() {
  return <Markdown source={readRepoFile("docs/scoring.md")} file="docs/scoring.md" />;
}
