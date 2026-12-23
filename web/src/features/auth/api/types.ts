/** The logged-in user, as GET /auth/me returns it. */
export type User = {
  id: number;
  email: string;
  created_at: string;
};

/** POST /auth/email/start: email a sign-in link and code. */
export type StartInput = { email: string; redirect?: string };

/** POST /auth/email/verify: the link's token, or the email and its code. */
export type VerifyInput = { token: string } | { email: string; code: string };

/** OAuth providers the API may have turned on. */
export type OAuthProvider = "google" | "github";
