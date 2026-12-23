// The auth feature's public surface. Import from "@/features/auth", not
// from files inside it, so its internals can move freely.
export { authKeys, meQueryOptions } from "./api/queries";
export { logoutMutationOptions } from "./api/mutations";
export { useCurrentUser } from "./api/use-current-user";
export type { User } from "./api/types";
export { AuthForm } from "./components/auth-form";
export { AuthLayout } from "./components/auth-layout";
export { VerifyLink } from "./components/verify-link";
export { safeRedirect } from "./utils/redirect";
