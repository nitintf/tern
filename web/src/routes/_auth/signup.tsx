import { createFileRoute } from "@tanstack/react-router";
import { AuthForm } from "@/features/auth";
import { validateAuthSearch } from "./-search";

export const Route = createFileRoute("/_auth/signup")({
  validateSearch: validateAuthSearch,
  component: function Page() {
    const { redirect, auth_error } = Route.useSearch();
    return <AuthForm mode="signup" redirect={redirect} oauthError={auth_error} />;
  },
});
