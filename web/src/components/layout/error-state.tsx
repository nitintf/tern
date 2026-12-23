import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";

/** A failed load, with a retry. */
export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  const { t } = useTranslation();
  return (
    <div role="alert" className="pinstripe flex flex-col items-start gap-5 border-b px-8 py-12">
      <p className="max-w-[560px] text-[19px] leading-[26.6px]">{message}</p>
      {onRetry && (
        <Button variant="outline" onClick={onRetry}>
          {t("actions.retry")}
        </Button>
      )}
    </div>
  );
}
