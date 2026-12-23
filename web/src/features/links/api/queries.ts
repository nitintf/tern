import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import { getLink, listLinks } from "./links.api";

export const linksKeys = {
  all: ["links"] as const,
  list: () => [...linksKeys.all, "list"] as const,
  detail: (code: string) => [...linksKeys.all, "detail", code] as const,
};

/** The user's links, newest first, one page per "Load more". */
export const linksInfiniteQueryOptions = () =>
  infiniteQueryOptions({
    queryKey: linksKeys.list(),
    queryFn: ({ pageParam, signal }) => listLinks({ cursor: pageParam, signal }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor,
  });

/** One link, by code. 404 if it doesn't exist or isn't the user's. */
export const linkQueryOptions = (code: string) =>
  queryOptions({
    queryKey: linksKeys.detail(code),
    queryFn: ({ signal }) => getLink(code, signal),
  });
