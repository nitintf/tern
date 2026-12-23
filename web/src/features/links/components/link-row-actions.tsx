import { Link as RouterLink } from "@tanstack/react-router";
import { ArrowRight, Copy, Ellipsis, ExternalLink, Power } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import type { Link } from "../api/types";
import { copyWithToast } from "../utils/copy";
import { displayShortUrl } from "../utils/format";
import { DisableLinkDialog } from "./disable-link-dialog";

export function LinkRowActions({ link }: { link: Link }) {
  const { t } = useTranslation("links");
  const [confirmOpen, setConfirmOpen] = useState(false);
  const short = displayShortUrl(link.short_url);

  return (
    <div className="flex justify-end">
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            variant="ghost"
            size="icon"
            onClick={() => void copyWithToast(link.short_url, short, t)}
            aria-label={t("row.copy", { link: short })}
          >
            <Copy aria-hidden="true" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>{t("row.copyTooltip")}</TooltipContent>
      </Tooltip>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="ghost" size="icon" aria-label={t("row.more", { link: short })}>
            <Ellipsis aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-60">
          <DropdownMenuItem asChild>
            <RouterLink to="/links/$code" params={{ code: link.code }}>
              <ArrowRight aria-hidden="true" />
              {t("row.details")}
            </RouterLink>
          </DropdownMenuItem>
          <DropdownMenuItem asChild>
            <a href={link.url} target="_blank" rel="noreferrer noopener">
              <ExternalLink aria-hidden="true" />
              {t("row.openDestination")}
            </a>
          </DropdownMenuItem>
          <DropdownMenuItem
            variant="destructive"
            disabled={link.status !== "active"}
            onSelect={() => setConfirmOpen(true)}
          >
            <Power aria-hidden="true" />
            {t("row.disable")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <DisableLinkDialog link={link} open={confirmOpen} onOpenChange={setConfirmOpen} />
    </div>
  );
}
