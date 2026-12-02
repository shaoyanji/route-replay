"use client";

import { useSearchParams } from "next/navigation";
import { RunView } from "./run-view";
import { SubmitForm } from "./submit-form";

export function SubmitFlow() {
  const params = useSearchParams();
  const run = params.get("run");
  return run ? <RunView runId={run} /> : <SubmitForm initialDataset={params.get("dataset") ?? ""} />;
}
