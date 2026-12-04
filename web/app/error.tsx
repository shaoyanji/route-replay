"use client";

import { Button, Container } from "@/components/ui";

export default function ErrorPage({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  return (
    <Container className="py-24">
      <p className="font-mono text-sm text-bad">Error</p>
      <h1 className="mt-2 text-3xl font-semibold tracking-tight">This page failed to render.</h1>
      <p className="mt-3 max-w-lg text-muted">{error.message || "An unexpected error occurred."}</p>
      {error.digest && <p className="mt-1 font-mono text-xs text-faint">digest {error.digest}</p>}
      <Button className="mt-6" onClick={reset}>
        Try again
      </Button>
    </Container>
  );
}
