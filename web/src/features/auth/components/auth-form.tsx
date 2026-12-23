import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { errorMessage } from "@/lib/api-errors";
import { startEmailLoginMutationOptions } from "../api/mutations";
import { type EmailForm, emailSchema } from "../utils/schemas";
import { CheckEmail } from "./check-email";
import { FormAlert } from "./form-alert";
import { OAuthButtons } from "./oauth-buttons";

type AuthFormProps = {
  mode: "login" | "signup";
  /** From ?redirect=: where the user was headed before signing in. */
  redirect?: string;
  /** From ?auth_error= after a failed Google or GitHub round trip. */
  oauthError?: string;
};

/**
 * Sign in or sign up: both ask for an email and send a link and code. The
 * API decides which email to send; the two pages differ only in words.
 */
export function AuthForm({ mode, redirect, oauthError }: AuthFormProps) {
  const { t } = useTranslation("auth");
  const [sentTo, setSentTo] = useState<string | null>(null);
  const start = useMutation(startEmailLoginMutationOptions());
  const form = useForm<EmailForm>({ resolver: zodResolver(emailSchema), defaultValues: { email: "" } });

  const onSubmit = form.handleSubmit(({ email }) =>
    start.mutate({ email, redirect }, { onSuccess: () => setSentTo(email) }),
  );

  if (sentTo) {
    return (
      <CheckEmail
        email={sentTo}
        redirect={redirect}
        onResend={() => start.mutateAsync({ email: sentTo, redirect })}
        onChangeEmail={() => {
          start.reset();
          setSentTo(null);
        }}
      />
    );
  }

  const formError = start.error
    ? errorMessage(start.error, t, "auth")
    : oauthError
      ? t(`oauthErrors.${oauthError}`, { defaultValue: t("oauthErrors.failed") })
      : null;

  return (
    <div className="flex w-full max-w-[400px] flex-col gap-5">
      <div>
        <p className="kicker mb-3">{t(`${mode}.kicker`)}</p>
        <h1 className="mb-2 text-[32px] leading-10 tracking-[-0.64px]">{t(`${mode}.title`)}</h1>
        <p className="text-base leading-normal text-ink-muted">{t(`${mode}.subtitle`)}</p>
      </div>

      <OAuthButtons />

      <div className="flex items-center gap-3.5 text-xs uppercase text-ink-muted">
        <span className="h-px flex-1 bg-hairline" />
        {t("orEmail")}
        <span className="h-px flex-1 bg-hairline" />
      </div>

      <Form {...form}>
        <form noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
          {formError && <FormAlert>{formError}</FormAlert>}
          <FormField
            control={form.control}
            name="email"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t("fields.email")}</FormLabel>
                <FormControl>
                  <Input className="h-12" type="email" autoComplete="email" autoFocus placeholder={t("fields.emailPlaceholder")} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
          <Button type="submit" disabled={start.isPending} className="mt-1">
            {start.isPending ? t("pending") : t(`${mode}.submit`)}
          </Button>
          <p className="text-[13px] text-ink-muted">{t("noPassword")}</p>
        </form>
      </Form>

      <p className="border-t pt-4 text-sm text-ink-muted">
        {t(`${mode}.switchPrompt`)}{" "}
        <Link
          to={mode === "login" ? "/signup" : "/login"}
          search={{ redirect }}
          className="text-ink underline underline-offset-4"
        >
          {t(`${mode}.switchLink`)}
        </Link>
      </p>
    </div>
  );
}
