import { useTranslation } from "react-i18next";
import { useCurrentUser } from "@/features/auth";
import { longDate } from "../utils/time";

/**
 * The account's email and age. Plain text, not read-only inputs: there
 * is nothing to edit, so no field focus or text caret either.
 */
export function ProfileFields() {
  const { t } = useTranslation("settings");
  const user = useCurrentUser();
  return (
    <dl className="flex flex-col gap-5">
      <Field label={t("profile.email")} value={user.email} hint={t("profile.emailHint")} />
      <Field label={t("profile.since")} value={longDate.format(new Date(user.created_at))} />
    </dl>
  );
}

function Field({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="flex flex-col gap-2">
      <dt className="label-caps">{label}</dt>
      <dd className="flex h-12 items-center border bg-mist px-4 break-all">{value}</dd>
      {hint && <dd className="text-[13px] text-ink-muted">{hint}</dd>}
    </div>
  );
}
