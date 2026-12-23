import { createFileRoute } from "@tanstack/react-router";
import { AnalyticsPage } from "@/features/analytics";
import { LinksSearch } from "@/features/links";

export const Route = createFileRoute("/_app/analytics")({
  component: () => <AnalyticsPage search={<LinksSearch />} />,
});
