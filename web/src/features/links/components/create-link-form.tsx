import { zodResolver } from "@hookform/resolvers/zod";
import { Link as RouterLink, useNavigate } from "@tanstack/react-router";
import { ArrowRight, ChevronDown } from "lucide-react";
import { type ReactNode, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { isApiError } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import { SHORT_DOMAIN } from "@/lib/config";
import { cn } from "@/lib/utils";
import { displayShortUrl } from "../utils/format";
import {
  type CreateLinkForm as Values,
  createLinkDefaults,
  createLinkSchema,
  EXPIRY_PRESETS,
  expiryDate,
  toCreateInput,
} from "../utils/schemas";
import { LinkPreviewCard } from "./link-preview-card";
import { RoutingSummary } from "./routing-summary";
import { TargetingFields } from "./targeting-fields";
import { useCreateLink } from "./use-create-link";

/** API error codes that belong to one field rather than the whole form. */
const FIELD_ERRORS: Record<string, keyof Values> = {
  invalid_url: "url",
  unsafe_url: "url",
  invalid_alias: "alias",
  code_taken: "alias",
  invalid_expiry: "expiresAt",
};

/** A segmented radio option: the radio itself is hidden, the label is the button. */
function Segment({ value, label, hint, active }: { value: string; label: string; hint?: string; active: boolean }) {
  return (
    <FormItem className="flex-1 [&+&]:border-l">
      <FormLabel
        className={cn(
          "flex h-full cursor-pointer flex-col items-start justify-center gap-1 px-4.5 py-4 has-[:focus-visible]:outline-2 has-[:focus-visible]:-outline-offset-2 has-[:focus-visible]:outline-ink",
          active ? "bg-graphite text-white" : "bg-white hover:bg-stone",
        )}
      >
        <FormControl>
          <RadioGroupItem value={value} className="sr-only" />
        </FormControl>
        <span>{label}</span>
        {hint && <span className={cn("text-[13px] normal-case", active ? "text-graphite-muted" : "text-ink-muted")}>{hint}</span>}
      </FormLabel>
    </FormItem>
  );
}

type SectionProps = {
  n: number;
  title: string;
  hint: string;
  children: ReactNode;
  /** Folded until opened; open regardless when it holds an error. */
  collapsible?: { open: boolean; onToggle: () => void };
};

/** One numbered step of the form, in its own panel. */
function Section({ n, title, hint, children, collapsible }: SectionProps) {
  const { t } = useTranslation("links");
  const open = !collapsible || collapsible.open;
  const head = (
    <>
      <span className="flex size-7 flex-none items-center justify-center bg-graphite font-mono text-xs text-white" aria-hidden="true">
        {n}
      </span>
      <span className="flex min-w-0 flex-1 flex-col gap-0.5 text-left">
        <span className="flex items-center gap-2 text-sm uppercase">
          {title}
          {collapsible && <span className="border px-1.5 text-[11px] text-ink-muted">{t("create.step.optional")}</span>}
        </span>
        <span className="text-[13px] text-ink-muted">{hint}</span>
      </span>
    </>
  );
  return (
    <section className="panel" aria-label={title}>
      {collapsible ? (
        <button
          type="button"
          aria-expanded={open}
          onClick={collapsible.onToggle}
          className={cn("flex w-full items-center gap-4 px-6 py-5 hover:bg-mist", open && "border-b")}
        >
          {head}
          <ChevronDown className={cn("size-4 flex-none transition-transform", open && "rotate-180")} aria-hidden="true" />
        </button>
      ) : (
        <div className="flex items-center gap-4 border-b px-6 py-5">{head}</div>
      )}
      {open && <div className="flex flex-col gap-6 px-6 py-6">{children}</div>}
    </section>
  );
}

export function CreateLinkForm() {
  const { t } = useTranslation("links");
  const navigate = useNavigate();
  const create = useCreateLink();
  const form = useForm<Values>({ resolver: zodResolver(createLinkSchema), defaultValues: createLinkDefaults });
  const [url, mode, alias, expiry, expiresAt, ios, android, geo] = useWatch({
    control: form.control,
    name: ["url", "mode", "alias", "expiry", "expiresAt", "ios", "android", "geo"],
  });
  const [targetingOpen, setTargetingOpen] = useState(false);
  const errors = form.formState.errors;
  const targetingShown = targetingOpen || !!errors.ios || !!errors.android || !!errors.geo;

  const onSubmit = form.handleSubmit((values) =>
    create.create(toCreateInput(values), {
      onSuccess: (link) => {
        toast.success(t("create.created", { link: displayShortUrl(link.short_url) }));
        void navigate({ to: "/links/$code", params: { code: link.code } });
      },
      onError: (err) => {
        const field = isApiError(err) ? FIELD_ERRORS[err.code] : undefined;
        if (field && isApiError(err)) {
          form.setError(field, { message: `links:errors.${err.code}` }, { shouldFocus: true });
        } else {
          form.setError("root", { message: errorMessage(err, t, "links") });
        }
      },
    }),
  );

  return (
    <div className="grid flex-1 items-start gap-8 p-8 xl:grid-cols-[minmax(0,1fr)_400px]">
      <Form {...form}>
        <form noValidate onSubmit={onSubmit} className="flex min-w-0 flex-col gap-6">
          {errors.root && (
            <p role="alert" className="border border-destructive bg-[#f6e3df] px-4 py-3 text-sm text-destructive">
              {errors.root.message}
            </p>
          )}

          <Section n={1} title={t("create.step.destination")} hint={t("create.step.destinationHint")}>
            <FormField
              control={form.control}
              name="url"
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t("create.url")}</FormLabel>
                  <FormControl>
                    <Input type="url" autoFocus placeholder={t("create.urlPlaceholder")} {...field} />
                  </FormControl>
                  <FormDescription>{t("create.urlHint")}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </Section>

          <Section n={2} title={t("create.step.code")} hint={t("create.step.codeHint")}>
            <FormField
              control={form.control}
              name="mode"
              render={({ field }) => (
                <FormItem>
                  <FormLabel className="sr-only">{t("create.codeLabel")}</FormLabel>
                  <RadioGroup value={field.value} onValueChange={field.onChange} className="flex gap-0 border">
                    <Segment value="random" label={t("create.random")} hint={t("create.randomHint")} active={field.value === "random"} />
                    <Segment value="custom" label={t("create.custom")} hint={t("create.customHint")} active={field.value === "custom"} />
                  </RadioGroup>
                </FormItem>
              )}
            />
            {mode === "custom" && (
              <FormField
                control={form.control}
                name="alias"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t("create.alias")}</FormLabel>
                    <div className="flex">
                      <span className="flex flex-none items-center border border-r-0 bg-mist px-4 font-mono text-sm text-ink-muted">{SHORT_DOMAIN}/</span>
                      <FormControl>
                        <Input autoComplete="off" spellCheck={false} placeholder="launch-day" className="min-w-0 flex-1 font-mono" {...field} />
                      </FormControl>
                    </div>
                    <FormDescription>{t("create.aliasHint")}</FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            )}
          </Section>

          <Section n={3} title={t("create.step.expiry")} hint={t("create.step.expiryHint")}>
            <FormField
              control={form.control}
              name="expiry"
              render={({ field }) => (
                <FormItem>
                  <FormLabel className="sr-only">{t("create.expires")}</FormLabel>
                  <RadioGroup value={field.value} onValueChange={field.onChange} className="flex gap-0 border">
                    {EXPIRY_PRESETS.map((p) => (
                      <Segment key={p} value={p} label={t(`create.expiry.${p}`)} active={field.value === p} />
                    ))}
                  </RadioGroup>
                  <FormDescription>{t("create.expiresHint")}</FormDescription>
                </FormItem>
              )}
            />
            {expiry === "custom" && (
              <FormField
                control={form.control}
                name="expiresAt"
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t("create.expiresAt")}</FormLabel>
                    <FormControl>
                      <Input type="datetime-local" {...field} />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
            )}
          </Section>

          <Section
            n={4}
            title={t("create.step.targeting")}
            hint={t("create.step.targetingHint")}
            collapsible={{ open: targetingShown, onToggle: () => setTargetingOpen(!targetingShown) }}
          >
            <TargetingFields control={form.control} />
          </Section>

          <div className="flex gap-3">
            <Button asChild variant="outline" size="lg" className="flex-1">
              <RouterLink to="/links">{t("common:actions.cancel")}</RouterLink>
            </Button>
            <Button type="submit" size="lg" disabled={create.isPending} className="flex-[2]">
              {create.isPending ? t("create.pending") : t("create.submit")}
              <ArrowRight aria-hidden="true" />
            </Button>
          </div>
        </form>
      </Form>

      <aside aria-label={t("create.preview")} className="flex flex-col gap-6 xl:sticky xl:top-8">
        <LinkPreviewCard code={mode === "custom" && alias ? alias : null} url={url} expires={expiryDate(expiry, expiresAt)} />
        <RoutingSummary url={url} ios={ios} android={android} geo={geo} />
        <p className="text-sm leading-normal text-ink-muted">{t("create.idempotency")}</p>
      </aside>
    </div>
  );
}
