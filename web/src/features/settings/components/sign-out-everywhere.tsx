import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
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
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { logoutMutationOptions } from "@/features/auth";
import { errorMessage } from "@/lib/api-errors";

/** Ends every session, this one included (POST /auth/logout-all). */
export function SignOutEverywhere() {
  const { t } = useTranslation("settings");
  const qc = useQueryClient();
  const router = useRouter();
  const logoutAll = useMutation(logoutMutationOptions(qc, true));

  const confirm = () =>
    logoutAll.mutate(undefined, {
      onSuccess: () => void router.navigate({ to: "/login" }),
      onError: (err) => toast.error(errorMessage(err, t, "settings")),
    });

  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button variant="secondary" className="self-start" disabled={logoutAll.isPending}>
          {t("sessions.button")}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle className="kicker">{t("sessions.confirmTitle")}</AlertDialogTitle>
        </AlertDialogHeader>
        <AlertDialogDescription className="p-6 text-[17px] leading-[1.45] text-ink">{t("sessions.confirmBody")}</AlertDialogDescription>
        <AlertDialogFooter>
          <AlertDialogCancel>{t("sessions.keep")}</AlertDialogCancel>
          <AlertDialogAction onClick={confirm}>{t("sessions.confirm")}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
