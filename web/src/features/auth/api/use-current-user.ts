import { useSuspenseQuery } from "@tanstack/react-query";
import { meQueryOptions } from "./queries";
import type { User } from "./types";

/**
 * The logged-in user, inside the signed-in part of the app. The _app
 * route's guard has already loaded it, so this never suspends there.
 */
export function useCurrentUser(): User {
  const { data } = useSuspenseQuery(meQueryOptions());
  if (!data) throw new Error("useCurrentUser: no session; use it only under the _app route");
  return data;
}
