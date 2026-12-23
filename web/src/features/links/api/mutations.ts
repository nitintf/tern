import { type InfiniteData, mutationOptions, type QueryClient } from "@tanstack/react-query";
import { createLink, disableLink } from "./links.api";
import { linksKeys } from "./queries";
import type { CreateLinkInput, Link, LinksPage } from "./types";

type LinksData = InfiniteData<LinksPage, string | undefined>;

/** Applies fn to every cached link in the list, keeping the pages. */
function mapLinks(data: LinksData | undefined, fn: (l: Link) => Link): LinksData | undefined {
  if (!data) return data;
  return { ...data, pages: data.pages.map((p) => ({ ...p, links: p.links.map(fn) })) };
}

export type CreateLinkVariables = { input: CreateLinkInput; idempotencyKey: string };

export const createLinkMutationOptions = (qc: QueryClient) =>
  mutationOptions({
    mutationKey: [...linksKeys.all, "create"],
    mutationFn: ({ input, idempotencyKey }: CreateLinkVariables) => createLink(input, idempotencyKey),
    onSuccess: (created) => {
      qc.setQueryData(linksKeys.detail(created.code), created);
      // Put it on top of the list at once; the refetch then agrees with the server.
      qc.setQueryData<LinksData>(linksKeys.list(), (data) => {
        if (!data?.pages[0]) return data;
        const [first, ...rest] = data.pages;
        return { ...data, pages: [{ ...first, links: [created, ...first.links] }, ...rest] };
      });
      return qc.invalidateQueries({ queryKey: linksKeys.list() });
    },
  });

/** Disables optimistically: the link changes before the server answers. */
export const disableLinkMutationOptions = (qc: QueryClient) =>
  mutationOptions({
    mutationKey: [...linksKeys.all, "disable"],
    mutationFn: (code: string) => disableLink(code),
    onMutate: async (code) => {
      await Promise.all([
        qc.cancelQueries({ queryKey: linksKeys.list() }),
        qc.cancelQueries({ queryKey: linksKeys.detail(code) }),
      ]);
      const previousList = qc.getQueryData<LinksData>(linksKeys.list());
      const previousLink = qc.getQueryData<Link>(linksKeys.detail(code));
      const disable = (l: Link): Link => (l.code === code ? { ...l, status: "disabled" } : l);
      qc.setQueryData<LinksData>(linksKeys.list(), (data) => mapLinks(data, disable));
      qc.setQueryData<Link>(linksKeys.detail(code), (l) => (l ? disable(l) : l));
      return { previousList, previousLink };
    },
    onError: (_err, code, context) => {
      qc.setQueryData(linksKeys.list(), context?.previousList);
      qc.setQueryData(linksKeys.detail(code), context?.previousLink);
    },
    onSuccess: (updated) => {
      qc.setQueryData(linksKeys.detail(updated.code), updated);
      qc.setQueryData<LinksData>(linksKeys.list(), (data) =>
        mapLinks(data, (l) => (l.code === updated.code ? updated : l)),
      );
    },
  });
