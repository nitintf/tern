import { Apple, Globe, Plus, Smartphone, X } from "lucide-react";
import { type Control, useFieldArray, useWatch } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage } from "@/components/ui/form";
import { Input } from "@/components/ui/input";
import type { CreateLinkForm } from "../utils/schemas";
import { CountryPicker } from "./country-picker";

/** The most countries a link can target; internal/link MaxGeoTargets. */
const MAX_GEO = 50;

/** Device and country destinations. Every one is optional. */
export function TargetingFields({ control }: { control: Control<CreateLinkForm> }) {
  const { t } = useTranslation("links");
  const geo = useFieldArray({ control, name: "geo" });
  const rows = useWatch({ control, name: "geo" });
  const taken = rows.map((r) => r.country).filter(Boolean);

  return (
    <div className="flex flex-col gap-6">
      <div className="grid gap-5 md:grid-cols-2">
        {(["ios", "android"] as const).map((name) => (
          <FormField
            key={name}
            control={control}
            name={name}
            render={({ field }) => (
              <FormItem>
                <FormLabel className="flex items-center gap-2">
                  {name === "ios" ? <Apple className="size-4" aria-hidden="true" /> : <Smartphone className="size-4" aria-hidden="true" />}
                  {t(`targeting.${name}`)}
                </FormLabel>
                <FormControl>
                  <Input type="url" placeholder={t(`targeting.${name}Placeholder`)} {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        ))}
      </div>

      <div className="flex flex-col gap-3">
        <span className="flex items-center gap-2 text-sm uppercase">
          <Globe className="size-4" aria-hidden="true" />
          {t("targeting.geo")}
        </span>
        {geo.fields.map((row, i) => (
          <div key={row.id} className="flex items-start gap-2">
            <FormField
              control={control}
              name={`geo.${i}.country`}
              render={({ field, fieldState }) => (
                <FormItem className="w-[220px] flex-none">
                  <FormLabel className="sr-only">{t("targeting.country")}</FormLabel>
                  <CountryPicker value={field.value} onChange={field.onChange} taken={taken} invalid={!!fieldState.error} />
                  <FormMessage />
                </FormItem>
              )}
            />
            <FormField
              control={control}
              name={`geo.${i}.url`}
              render={({ field }) => (
                <FormItem className="min-w-0 flex-1">
                  <FormLabel className="sr-only">{t("targeting.countryUrl")}</FormLabel>
                  <FormControl>
                    <Input type="url" placeholder="https://example.de/" {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
            <Button type="button" variant="outline" size="icon" onClick={() => geo.remove(i)} aria-label={t("targeting.remove")} className="size-[54px]!">
              <X aria-hidden="true" />
            </Button>
          </div>
        ))}
        {geo.fields.length < MAX_GEO && (
          <Button type="button" variant="outline" onClick={() => geo.append({ country: "", url: "" })} className="border-dashed">
            <Plus aria-hidden="true" />
            {t("targeting.addCountry")}
          </Button>
        )}
        <FormDescription>{t("targeting.order")}</FormDescription>
      </div>
    </div>
  );
}
