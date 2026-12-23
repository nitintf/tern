import { createFileRoute } from "@tanstack/react-router";
import { LinksPage, linksInfiniteQueryOptions } from "@/features/links";

export const Route = createFileRoute("/_app/links/")({
  // Start the first page while the route code loads.
  loader: ({ context }) => void context.queryClient.prefetchInfiniteQuery(linksInfiniteQueryOptions()),
  component: LinksPage,
});
