import { Check, ChevronsUpDown } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { flag } from "@/features/analytics";
import { cn } from "@/lib/utils";
import { COUNTRIES, countryName } from "../utils/countries";

type Props = {
  value: string;
  onChange: (code: string) => void;
  /** Codes already used by other rows, shown but not pickable. */
  taken?: string[];
  invalid?: boolean;
  id?: string;
};

/** A searchable country list: 250 entries are too many for a plain select. */
export function CountryPicker({ value, onChange, taken = [], invalid, id }: Props) {
  const { t } = useTranslation("links");
  const [open, setOpen] = useState(false);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          id={id}
          type="button"
          variant="outline"
          role="combobox"
          aria-expanded={open}
          aria-invalid={invalid}
          className={cn("h-[54px]! w-full justify-between bg-white! px-4! normal-case!", !value && "text-ink-muted")}
        >
          <span className="flex min-w-0 items-center gap-2.5 truncate text-[15px]">
            {value && <span aria-hidden="true">{flag(value)}</span>}
            {value ? countryName(value) : t("targeting.pickCountry")}
          </span>
          <ChevronsUpDown className="size-4 opacity-60" aria-hidden="true" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-[280px] p-0">
        <Command>
          <CommandInput placeholder={t("targeting.searchCountry")} />
          <CommandList className="max-h-[300px]">
            <CommandEmpty>{t("targeting.noCountry")}</CommandEmpty>
            <CommandGroup>
              {COUNTRIES.map((c) => {
                const used = taken.includes(c.code) && c.code !== value;
                return (
                  <CommandItem
                    key={c.code}
                    value={`${c.name} ${c.code}`}
                    disabled={used}
                    onSelect={() => {
                      onChange(c.code);
                      setOpen(false);
                    }}
                  >
                    <span aria-hidden="true">{flag(c.code)}</span>
                    <span className="truncate">{c.name}</span>
                    {value === c.code && <Check className="ml-auto size-4" aria-hidden="true" />}
                  </CommandItem>
                );
              })}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
