import { createFileRoute } from "@tanstack/react-router";
import { VerifyLink } from "@/features/auth";

/** Where a sign-in email's link lands: /verify?token=...&redirect=/links */
export const Route = createFileRoute("/_auth/verify")({
  validateSearch: (search: Record<string, unknown>): { token?: string; redirect?: string } => ({
    token: typeof search.token === "string" ? search.token : undefined,
    redirect: typeof search.redirect === "string" ? search.redirect : undefined,
  }),
  component: function Page() {
    const { token, redirect } = Route.useSearch();
    return <VerifyLink token={token} redirect={redirect} />;
  },
});
