import type { Metadata } from "next";
import { Container } from "@/components/ui";
import { Dashboard } from "./dashboard";

export const metadata: Metadata = { title: "Dashboard" };

export default function DashboardPage() {
  return (
    <Container>
      <Dashboard />
    </Container>
  );
}
