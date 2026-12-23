/** ?redirect= and ?auth_error=, shared by the login and signup routes. */
export type AuthSearch = { redirect?: string; auth_error?: string };

export function validateAuthSearch(search: Record<string, unknown>): AuthSearch {
  return {
    redirect: typeof search.redirect === "string" ? search.redirect : undefined,
    auth_error: typeof search.auth_error === "string" ? search.auth_error : undefined,
  };
}
