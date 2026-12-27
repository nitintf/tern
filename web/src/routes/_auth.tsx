import { createFileRoute, Outlet, redirect } from "@tanstack/react-router";
import { AuthLayout, meQueryOptions } from "@/features/auth";

/** Login and signup. Already signed in? Skip straight to the app. */
export const Route = createFileRoute("/_auth")({
  beforeLoad: async ({ context }) => {
    const user = await context.queryClient.query({ ...meQueryOptions(), staleTime: "static" });
    if (user) throw redirect({ to: "/overview" });
  },
  component: () => (
    <AuthLayout>
      <Outlet />
    </AuthLayout>
  ),
});
