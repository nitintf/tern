import { zodResolver } from "@hookform/resolvers/zod";
import { Link as RouterLink, useNavigate } from "@tanstack/react-router";
import { ArrowRight } from "lucide-react";
import { useForm, useWatch } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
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
          active ? "bg-graphite text-white" : "hover:bg-stone",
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

export function CreateLinkForm() {
  const { t } = useTranslation("links");
  const navigate = useNavigate();
  const create = useCreateLink();
  const form = useForm<Values>({ resolver: zodResolver(createLinkSchema), defaultValues: createLinkDefaults });
  const [url, mode, alias, expiry, expiresAt] = useWatch({
    control: form.control,
    name: ["url", "mode", "alias", "expiry", "expiresAt"],
  });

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
    <div className="grid flex-1 grid-cols-[minmax(0,1fr)_minmax(0,520px)]">
      <Form {...form}>
        <form noValidate onSubmit={onSubmit} className="flex max-w-[640px] flex-col gap-7 px-8 py-10">
          {form.formState.errors.root && (
            <p role="alert" className="border border-destructive bg-[#f6e3df] px-4 py-3 text-sm text-destructive">
              {form.formState.errors.root.message}
            </p>
          )}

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

          <FormField
            control={form.control}
            name="mode"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t("create.codeLabel")}</FormLabel>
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
                  <div className="flex border bg-white focus-within:outline-2 focus-within:-outline-offset-2 focus-within:outline-ink">
                    <span className="flex items-center border-r bg-mist px-3.5 font-mono text-sm text-ink-muted">{SHORT_DOMAIN}/</span>
                    <FormControl>
                      <input
                        autoComplete="off"
                        spellCheck={false}
                        placeholder="launch-day"
                        className="h-[52px] min-w-0 flex-1 bg-transparent px-3.5 font-mono text-[15px] outline-none"
                        {...field}
                      />
                    </FormControl>
                  </div>
                  <FormDescription>{t("create.aliasHint")}</FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          )}

          <FormField
            control={form.control}
            name="expiry"
            render={({ field }) => (
              <FormItem>
                <FormLabel>{t("create.expires")}</FormLabel>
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

          <div className="mt-2 flex">
            <RouterLink to="/links" className="label-caps flex h-15 flex-1 items-center justify-center border hover:bg-stone">
              {t("common:actions.cancel")}
            </RouterLink>
            <button
              type="submit"
              disabled={create.isPending}
              className="label-caps flex h-15 flex-[2] items-center justify-center gap-2.5 bg-coral text-ink hover:bg-[#d9482e] disabled:opacity-60"
            >
              {create.isPending ? t("create.pending") : t("create.submit")}
              <ArrowRight className="size-4" aria-hidden="true" />
            </button>
          </div>
        </form>
      </Form>

      <aside aria-label={t("create.preview")} className="pinstripe border-l bg-stone p-8">
        <LinkPreviewCard
          code={mode === "custom" && alias ? alias : null}
          url={url}
          expires={expiryDate(expiry, expiresAt)}
        />
        <p className="mt-6 text-sm leading-normal text-ink-muted">{t("create.idempotency")}</p>
      </aside>
    </div>
  );
}
