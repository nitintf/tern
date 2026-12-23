import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRef } from "react";
import { createLinkMutationOptions } from "../api/mutations";
import type { CreateLinkInput } from "../api/types";

/**
 * The create mutation plus an idempotency key per distinct request. A
 * retry of the same body reuses the key, so the API returns the first
 * link instead of making a second; a changed body gets a new key.
 */
export function useCreateLink() {
  const qc = useQueryClient();
  const mutation = useMutation(createLinkMutationOptions(qc));
  const last = useRef<{ body: string; key: string } | null>(null);

  function create(input: CreateLinkInput, opts?: Parameters<typeof mutation.mutate>[1]) {
    const body = JSON.stringify(input);
    if (last.current?.body !== body) last.current = { body, key: crypto.randomUUID() };
    mutation.mutate({ input, idempotencyKey: last.current.key }, opts);
  }

  return { ...mutation, create };
}
