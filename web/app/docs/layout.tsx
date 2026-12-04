import { DocsNav } from "@/components/docs-nav";
import { Container } from "@/components/ui";

export default function DocsLayout({ children }: LayoutProps<"/docs">) {
  return (
    <Container className="grid grid-cols-1 gap-10 py-10 md:grid-cols-[200px_minmax(0,1fr)] md:py-14">
      <DocsNav />
      <div className="min-w-0 max-w-3xl">{children}</div>
    </Container>
  );
}
