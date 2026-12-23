import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Link, useRouter } from "@tanstack/react-router";
import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { errorMessage } from "@/lib/api-errors";
import { verifyEmailLoginMutationOptions } from "../api/mutations";
import { safeRedirect } from "../utils/redirect";

/**
 * The page a sign-in link opens. It sends the token with a POST, not as
 * part of loading the page: mail scanners that open links to check them
 * would otherwise use up the link before the user does.
 */
export function VerifyLink({ token, redirect }: { token?: string; redirect?: string }) {
  const { t } = useTranslation("auth");
  const qc = useQueryClient();
  const router = useRouter();
  const verify = useMutation(verifyEmailLoginMutationOptions(qc));
  const sent = useRef(false);

  useEffect(() => {
    // Once: React runs effects twice in development, and a link works once.
    if (sent.current || !token) return;
    sent.current = true;
    verify.mutate({ token }, { onSuccess: () => router.history.replace(safeRedirect(redirect)) });
  }, [token, redirect, verify, router]);

  const failed = !token || verify.isError;
  return (
    <div className="flex w-full max-w-[400px] flex-col gap-5">
      <div>
        <p className="kicker mb-3">{t("verify.kicker")}</p>
        <h1 className="mb-2 text-[32px] leading-10 tracking-[-0.64px]">
          {failed ? t("verify.failedTitle") : t("verify.title")}
        </h1>
        <p role={failed ? "alert" : "status"} className="text-base leading-normal text-ink-muted">
          {failed ? (verify.error ? errorMessage(verify.error, t, "auth") : t("errors.invalid_link")) : t("verify.body")}
        </p>
      </div>
      {failed && (
        <Link
          to="/login"
          search={{ redirect }}
          className="label-caps flex h-12 items-center justify-center bg-coral text-ink hover:bg-[#d9482e]"
        >
          {t("verify.again")}
        </Link>
      )}
    </div>
  );
}
