import type { Metadata } from "next";
import { Suspense } from "react";
import { Container, PageHeader, Skeleton } from "@/components/ui";
import { SubmitFlow } from "./submit-flow";

export const metadata: Metadata = { title: "Submit a router" };

export default function SubmitPage() {
  return (
    <Container>
      <PageHeader eyebrow="Submit" title="Put your router on the same measurement as everyone else.">
        <p>Point the harness at a commit or paste a Go file. It is built, checked for determinism, replayed against the dataset and scored with the printed formula.</p>
      </PageHeader>
      <div className="py-8">
        <Suspense fallback={<Skeleton className="h-[480px] w-full" />}>
          <SubmitFlow />
        </Suspense>
      </div>
    </Container>
  );
}
