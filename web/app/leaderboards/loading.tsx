import { Container, Skeleton } from "@/components/ui";

export default function Loading() {
  return (
    <Container aria-busy="true" aria-live="polite">
      <span className="sr-only">Loading leaderboard…</span>
      <div className="space-y-3 border-b border-line pb-8 pt-14">
        <Skeleton className="h-3 w-24" />
        <Skeleton className="h-9 w-2/3" />
        <Skeleton className="h-4 w-1/2" />
      </div>
      <div className="space-y-2 py-8">
        {Array.from({ length: 6 }, (_, i) => (
          <Skeleton key={i} className="h-11 w-full" />
        ))}
      </div>
    </Container>
  );
}
