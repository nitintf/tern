import { queryOptions } from "@tanstack/react-query";
import { authKeys } from "@/features/auth";
import { listConnections, listSessions } from "./account.api";

export const accountKeys = {
  sessions: () => [...authKeys.all, "sessions"] as const,
  connections: () => [...authKeys.all, "connections"] as const,
};

export const sessionsQueryOptions = () =>
  queryOptions({
    queryKey: accountKeys.sessions(),
    queryFn: ({ signal }) => listSessions(signal),
  });

export const connectionsQueryOptions = () =>
  queryOptions({
    queryKey: accountKeys.connections(),
    queryFn: ({ signal }) => listConnections(signal),
  });
