import { createFileRoute, notFound } from "@tanstack/react-router";
import { ClicksPanel, RangePicker, StatsKpis } from "@/features/analytics";
import { LinkDetailPage, LinkNotFound, linkQueryOptions } from "@/features/links";
import { isApiError } from "@/lib/api-client";

export const Route = createFileRoute("/_app/links/$code")({
  loader: async ({ context, params }) => {
    try {
      await context.queryClient.ensureQueryData(linkQueryOptions(params.code));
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
        stats={
          <>
            <div className="flex justify-end border-b px-8 py-4">
              <RangePicker />
            </div>
            <StatsKpis code={code} />
            <ClicksPanel code={code} />
          </>
        }
      />
    );
  },
});
