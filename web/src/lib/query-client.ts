import { QueryCache, QueryClient } from "@tanstack/react-query";
import { isApiError } from "./api-client";

let onUnauthenticated: () => void = () => {};

/**
 * Sets what happens when any query finds the session gone (a 401): the
 * router uses it to send the user to the login page.
 */
export function setUnauthenticatedHandler(fn: () => void) {
  onUnauthenticated = fn;
}

export const queryClient = new QueryClient({
  queryCache: new QueryCache({
    onError: (err) => {
      if (isApiError(err, "unauthenticated")) onUnauthenticated();
    },
  }),
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      // A 4xx will not change on retry; only retry network and server errors.
      retry: (failureCount, err) => !(isApiError(err) && err.status < 500) && failureCount < 2,
    },
  },
});
