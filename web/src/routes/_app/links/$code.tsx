import { createFileRoute, notFound } from "@tanstack/react-router";
import { ClicksPanel } from "@/features/analytics";
import { LinkDetailPage, LinkNotFound, linkQueryOptions } from "@/features/links";
import { isApiError } from "@/lib/api-client";

export const Route = createFileRoute("/_app/links/$code")({
  loader: async ({ context, params }) => {
    try {
      await context.queryClient.query({ ...linkQueryOptions(params.code), staleTime: "static" });
    } catch (err) {
      // Another user's link is a 404 too, so this never leaks that it exists.
      if (isApiError(err, "not_found")) throw notFound();
      throw err;
    }
  },
  notFoundComponent: LinkNotFound,
  component: function Page() {
    const { code } = Route.useParams();
    return (
      <LinkDetailPage
        code={code}
        stats={<ClicksPanel code={code} />}
      />
    );
  },
});
