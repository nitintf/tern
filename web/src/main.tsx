import "./lib/i18n";
import "./styles/globals.css";
import { QueryClientProvider } from "@tanstack/react-query";
import { createRouter, RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { authKeys } from "@/features/auth";
import { queryClient, setUnauthenticatedHandler } from "@/lib/query-client";
import { routeTree } from "./routeTree.gen";

const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: "intent",
  // Route loaders read through TanStack Query, which does its own caching.
  defaultPreloadStaleTime: 0,
  scrollRestoration: true,
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

// A 401 from any query means the session ended (expired, or signed out on
// another device): forget the user and go to the login page.
setUnauthenticatedHandler(() => {
  queryClient.setQueryData(authKeys.me(), null);
  const { pathname, search } = router.state.location;
  if (pathname !== "/login") {
    void router.navigate({ to: "/login", search: { redirect: pathname + (search ? `?${new URLSearchParams(search as Record<string, string>)}` : "") } });
  }
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
