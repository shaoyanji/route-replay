import type { Metadata } from "next";
import { Markdown } from "@/components/markdown";
import { readRepoFile, section } from "@/lib/docs";

export const metadata: Metadata = { title: "Dataset format" };

export default function DatasetsDoc() {
  const readme = readRepoFile("README.md");
  return (
    <div className="space-y-12">
      <Markdown source={`# Dataset format\n\n${section(readme, "Dataset format")}`} file="README.md" />
      <Markdown source={readRepoFile("docs/datasets.md")} file="docs/datasets.md" shiftHeadings={1} />
    </div>
  );
}
