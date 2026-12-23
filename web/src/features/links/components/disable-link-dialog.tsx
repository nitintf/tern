import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { errorMessage } from "@/lib/api-errors";
import { disableLinkMutationOptions } from "../api/mutations";
import type { Link } from "../api/types";
import { displayShortUrl } from "../utils/format";

type Props = { link: Link; open: boolean; onOpenChange: (open: boolean) => void };

/** Asks before disabling: a disabled link can't be turned back on. */
export function DisableLinkDialog({ link, open, onOpenChange }: Props) {
  const { t } = useTranslation("links");
  const qc = useQueryClient();
  const disable = useMutation(disableLinkMutationOptions(qc));
  const short = displayShortUrl(link.short_url);

  function confirm() {
    onOpenChange(false);
    disable.mutate(link.code, {
      onSuccess: () => toast.success(t("disable.done", { link: short })),
      onError: (err) => toast.error(errorMessage(err, t, "links")),
    });
  }

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle className="kicker before:bg-destructive">{t("disable.title")}</AlertDialogTitle>
        </AlertDialogHeader>
        <div className="flex flex-col gap-4 p-6">
          <AlertDialogDescription className="text-[17px] leading-[1.45] text-ink">
            {t("disable.body", { link: short })}
          </AlertDialogDescription>
          <p className="text-sm text-ink-muted">{t("disable.cache")}</p>
        </div>
        <AlertDialogFooter>
          <AlertDialogCancel>{t("disable.keep")}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" onClick={confirm}>
            {t("disable.confirm")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
