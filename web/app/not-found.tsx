import { ButtonLink, Container } from "@/components/ui";

export default function NotFound() {
  return (
    <Container className="py-24">
      <p className="font-mono text-sm text-faint">404</p>
      <h1 className="mt-2 text-3xl font-semibold tracking-tight">Nothing was scored at this address.</h1>
      <p className="mt-3 max-w-lg text-muted">The dataset, strategy or page you asked for does not exist, or was never published.</p>
      <div className="mt-6 flex gap-3">
        <ButtonLink href="/leaderboards">Browse leaderboards</ButtonLink>
        <ButtonLink href="/" variant="secondary">Home</ButtonLink>
      </div>
    </Container>
  );
}
