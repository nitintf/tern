import { zodResolver } from "@hookform/resolvers/zod";
import { Link as RouterLink, useNavigate } from "@tanstack/react-router";
import { ArrowRight } from "lucide-react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { Form, FormControl, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { errorMessage } from "@/lib/api-errors";
import { type QuickCreateForm, quickCreateSchema } from "../utils/schemas";
import { useCreateLink } from "./use-create-link";

/** The empty dashboard: one field to make a first link, and three steps. */
export function FirstLinkPanel({ name }: { name?: string }) {
  const { t } = useTranslation("links");
  const navigate = useNavigate();
  const create = useCreateLink();
  const form = useForm<QuickCreateForm>({ resolver: zodResolver(quickCreateSchema), defaultValues: { url: "" } });
  const steps = t("firstRun.steps", { returnObjects: true }) as { title: string; body: string }[];

  const onSubmit = form.handleSubmit(({ url }) =>
    create.create(
      { url },
      { onSuccess: (link) => navigate({ to: "/links/$code", params: { code: link.code } }) },
    ),
  );

  return (
    <>
      <div className="pinstripe border-b bg-stone p-8">
        <div className="flex flex-col gap-7 bg-graphite p-12 text-white">
          <p className="kicker text-graphite-muted">
            {t("firstRun.kicker")}
            {name ? `, ${name}` : ""}
          </p>
          <h1 className="max-w-[760px] text-[51px] leading-[61.2px] tracking-[-1.02px]">{t("firstRun.title")}</h1>
          <Form {...form}>
            <form noValidate onSubmit={onSubmit} className="flex max-w-[880px] flex-col gap-2">
              <FormField
                control={form.control}
                name="url"
                render={({ field }) => (
                  <FormItem className="gap-2">
                    <FormLabel className="sr-only">{t("firstRun.urlLabel")}</FormLabel>
                    <div className="flex border border-graphite-hairline">
                      <FormControl>
                        <input
                          type="url"
                          placeholder={t("firstRun.placeholder")}
                          className="h-16 min-w-0 flex-1 bg-graphite-raised px-5 text-[17px] text-white outline-none placeholder:text-[#8f989b] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-coral"
                          {...field}
                        />
                      </FormControl>
                      <button
                        type="submit"
                        disabled={create.isPending}
                        className="label-caps flex w-[200px] items-center justify-center gap-2.5 bg-coral text-ink hover:bg-[#d9482e]"
                      >
                        {create.isPending ? t("create.pending") : t("firstRun.submit")}
                        <ArrowRight className="size-4" aria-hidden="true" />
                      </button>
                    </div>
                    <FormMessage className="text-[#ff9b85]" />
                  </FormItem>
                )}
              />
              {create.error && (
                <p role="alert" className="text-sm text-[#ff9b85]">
                  {errorMessage(create.error, t, "links")}
                </p>
              )}
            </form>
          </Form>
          <RouterLink to="/links/new" className="self-start text-sm text-graphite-muted underline underline-offset-3">
            {t("firstRun.fullForm")}
          </RouterLink>
        </div>
      </div>
      <ol className="grid grid-cols-3 border-b">
        {steps.map((s, i) => (
          <li key={s.title} className="flex flex-col gap-2.5 px-8 py-7 [&+&]:border-l">
            <span className="font-mono text-[13px] text-coral">{String(i + 1).padStart(2, "0")}</span>
            <span className="text-[22px] tracking-[-0.44px]">{s.title}</span>
            <span className="text-[15px] text-ink-muted">{s.body}</span>
          </li>
        ))}
      </ol>
    </>
  );
}
