import { createFileRoute, redirect } from "@tanstack/react-router";
import { AppShell } from "@/components/layout/app-shell";
import { meQueryOptions } from "@/features/auth";

/**
 * Everything behind login. The user lives in the TanStack Query cache
 * (key ["auth", "me"]), loaded here once; components read it with
 * useCurrentUser().
 */
export const Route = createFileRoute("/_app")({
  beforeLoad: async ({ context, location }) => {
    const user = await context.queryClient.query({ ...meQueryOptions(), staleTime: "static" });
    if (!user) throw redirect({ to: "/login", search: { redirect: location.href } });
  },
  component: AppShell,
});
