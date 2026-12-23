import { createFileRoute } from "@tanstack/react-router";
import { LandingPage } from "@/features/landing";

/** The public landing page. Signed-in visitors see a dashboard link in its nav. */
export const Route = createFileRoute("/")({
  component: LandingPage,
});
