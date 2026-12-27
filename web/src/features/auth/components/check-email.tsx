import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { errorMessage } from "@/lib/api-errors";
import { LOGIN_CODE_LENGTH } from "@/lib/limits";
import { verifyEmailLoginMutationOptions } from "../api/mutations";
import { safeRedirect } from "../utils/redirect";
import { type CodeForm, codeSchema } from "../utils/schemas";
import { FormAlert } from "./form-alert";

/** Seconds before "Send again" works, so a double click doesn't send two. */
const RESEND_AFTER = 30;

type CheckEmailProps = {
  email: string;
  redirect?: string;
  onResend: () => Promise<unknown>;
  onChangeEmail: () => void;
};

/**
 * After the email is sent: open the link, or type the code here, which
 * suits reading the email on a phone while signing in on a laptop.
 */
export function CheckEmail({ email, redirect, onResend, onChangeEmail }: CheckEmailProps) {
  const { t } = useTranslation("auth");
  const qc = useQueryClient();
  const router = useRouter();
  const verify = useMutation(verifyEmailLoginMutationOptions(qc));
  const form = useForm<CodeForm>({ resolver: zodResolver(codeSchema), defaultValues: { code: "" } });
  const [wait, setWait] = useState(RESEND_AFTER);
  const [resending, setResending] = useState(false);

  useEffect(() => {
    if (wait <= 0) return;
    const id = setTimeout(() => setWait((w) => w - 1), 1000);
    return () => clearTimeout(id);
  }, [wait]);

  const onSubmit = form.handleSubmit(({ code }) =>
    verify.mutate(
      { email, code },
      // A full path, maybe with a query string, so go through history.
      { onSuccess: () => router.history.replace(safeRedirect(redirect)) },
    ),
  );

  const resend = async () => {
    setResending(true);
    try {
      await onResend();
      verify.reset();
      form.reset();
      setWait(RESEND_AFTER);
      toast.success(t("check.resent"));
    } catch (err) {
      toast.error(errorMessage(err, t, "auth"));
    } finally {
      setResending(false);
    }
  };

  return (
    <div className="flex w-full max-w-[400px] flex-col gap-5">
      <div>
        <p className="kicker mb-3">{t("check.kicker")}</p>
        <h1 className="mb-2 text-[32px] leading-10 tracking-[-0.64px]">{t("check.title")}</h1>
        <p className="text-base leading-normal text-ink-muted">
          {t("check.body", { email })}
        </p>
      </div>

      <Form {...form}>
        <form noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
          {verify.error && <FormAlert>{errorMessage(verify.error, t, "auth")}</FormAlert>}
          <FormField
            control={form.control}
            name="code"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t("fields.code")}</FormLabel>
                <FormControl>
                  <Input
                    className="h-14 text-center font-mono text-2xl tracking-[0.4em]"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    autoFocus
                    maxLength={LOGIN_CODE_LENGTH}
                    placeholder={"0".repeat(LOGIN_CODE_LENGTH)}
                    {...field}
                    onChange={(e) => {
                      const digits = e.target.value.replace(/\D/g, "").slice(0, LOGIN_CODE_LENGTH);
                      field.onChange(digits);
                      // Pasting or typing the last digit signs in at once.
                      if (digits.length === LOGIN_CODE_LENGTH && !verify.isPending) void onSubmit();
                    }}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <Button type="submit" disabled={verify.isPending}>
            {verify.isPending ? t("pending") : t("check.submit")}
          </Button>
        </form>
      </Form>

      <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-4 text-sm text-ink-muted">
        <Button type="button" variant="link" size="sm" onClick={onChangeEmail} className="h-auto! px-0! text-ink">
          {t("check.changeEmail")}
        </Button>
        <Button
          type="button"
          variant="link"
          size="sm"
          onClick={() => void resend()}
          disabled={wait > 0 || resending}
          className="h-auto! px-0! text-ink disabled:text-ink-muted disabled:no-underline"
        >
          {wait > 0 ? t("check.resendIn", { seconds: wait }) : t("check.resend")}
        </Button>
      </div>
    </div>
  );
}
