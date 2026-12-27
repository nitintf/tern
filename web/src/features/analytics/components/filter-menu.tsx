import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, ListFilter } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { statsQueryOptions } from "../api/queries";
import { type Dimension, NONE, type StatsQuery } from "../api/types";
import { useStatsFilters } from "../hooks/use-stats-filters";
import { BucketIcon, bucketLabel } from "../utils/labels";

const num = new Intl.NumberFormat();

/**
 * The Filter button: pick a dimension, then one of its values, searched
 * by name. Values come from the same stats, up to 100 per dimension, so
 * every choice has clicks behind it.
 */
export function FilterMenu({ query, dimensions }: { query: StatsQuery; dimensions: Dimension[] }) {
  const { t } = useTranslation("analytics");
  const { toggle, filters } = useStatsFilters();
  const [open, setOpen] = useState(false);
  const [dim, setDim] = useState<Dimension | null>(null);
  const values = useQuery({ ...statsQueryOptions({ ...query, limit: 100 }), enabled: open && dim !== null });
  const buckets = dim ? (values.data?.breakdowns[dim] ?? []) : [];

  return (
    <Popover
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        if (!o) setDim(null);
      }}
    >
      <PopoverTrigger asChild>
        <Button variant="outline" size="sm">
          <ListFilter aria-hidden="true" />
          {t("filter.button")}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-[320px] p-0">
        <Command key={dim ?? "dimensions"}>
          {dim ? (
            <>
              <div className="flex items-center gap-1 border-b px-1 py-1">
                <Button variant="ghost" size="icon" onClick={() => setDim(null)} aria-label={t("filter.back")} className="size-8!">
                  <ChevronLeft aria-hidden="true" />
                </Button>
                <span className="text-xs uppercase">{t(`dimension.${dim}`)}</span>
              </div>
              <CommandInput placeholder={t("breakdown.search", { dimension: t(`dimension.${dim}`).toLowerCase() })} />
            </>
          ) : (
            <CommandInput placeholder={t("filter.pick")} />
          )}
          <CommandList className="max-h-[320px]">
            <CommandEmpty>{dim && values.isPending ? "…" : t("breakdown.noMatch")}</CommandEmpty>
            {dim === null ? (
              <CommandGroup>
                {dimensions.map((d) => (
                  <CommandItem key={d} value={t(`dimension.${d}`)} onSelect={() => setDim(d)}>
                    <BucketIcon d={d} name="" />
                    {t(`dimension.${d}`)}
                    {filters[d] !== undefined && <span className="ml-auto size-1.5 bg-coral" aria-hidden="true" />}
                  </CommandItem>
                ))}
              </CommandGroup>
            ) : (
              <CommandGroup>
                {buckets.map((b) => {
                  const label = bucketLabel(dim, b.name, t);
                  const value = b.name || NONE;
                  return (
                    <CommandItem
                      key={value}
                      value={`${label} ${value}`}
                      onSelect={() => {
                        if (filters[dim] !== value) toggle(dim, value);
                        setOpen(false);
                        setDim(null);
                      }}
                    >
                      <BucketIcon d={dim} name={b.name} />
                      <span className="truncate">{label}</span>
                      <span className="ml-auto font-mono text-xs text-ink-muted">{num.format(b.clicks)}</span>
                    </CommandItem>
                  );
                })}
              </CommandGroup>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
