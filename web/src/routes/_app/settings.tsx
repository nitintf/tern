import { createFileRoute } from "@tanstack/react-router";
import { useCallback } from "react";
import { LinksSearch } from "@/features/links";
import { type ConnectSearch, SettingsPage, useConnectResult } from "@/features/settings";

export const Route = createFileRoute("/_app/settings")({
  // ?connected= and ?connect_error=, set by the API after connecting Google or GitHub.
  validateSearch: (search: Record<string, unknown>): ConnectSearch => ({
    connected: typeof search.connected === "string" ? search.connected : undefined,
    connect_error: typeof search.connect_error === "string" ? search.connect_error : undefined,
  }),
  component: Settings,
});

function Settings() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const clear = useCallback(() => void navigate({ search: {}, replace: true }), [navigate]);
  useConnectResult(search, clear);
  return <SettingsPage search={<LinksSearch />} />;
}
