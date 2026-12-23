import type { TFunction } from "i18next";
import { toast } from "sonner";

/** Copies text and says so in a toast. */
export async function copyWithToast(text: string, label: string, t: TFunction): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    toast.success(t("common:actions.copied", { value: label }));
    return true;
  } catch {
    toast.error(t("common:actions.copyFailed"));
    return false;
  }
}
