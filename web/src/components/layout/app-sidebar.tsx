import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Link, useRouter } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { Logo } from "@/components/brand/logo";
import { logoutMutationOptions, useCurrentUser } from "@/features/auth";
import { cn } from "@/lib/utils";

const NAV = [
  { to: "/overview", key: "overview" },
  { to: "/links", key: "links" },
  { to: "/analytics", key: "analytics" },
  { to: "/settings", key: "settings" },
] as const;

function initials(email: string) {
  return email.slice(0, 2).toUpperCase();
}

export function AppSidebar() {
  const { t } = useTranslation();
  const user = useCurrentUser();
  const qc = useQueryClient();
  const router = useRouter();
  const logout = useMutation(logoutMutationOptions(qc));

  return (
    <aside className="flex min-h-0 w-60 flex-none flex-col overflow-y-auto border-r">
      <Link to="/overview" className="flex h-15 flex-none items-center border-b px-6">
        <Logo />
      </Link>
      <nav aria-label={t("nav.label")} className="flex flex-col text-sm uppercase">
        {NAV.map((item) => (
          <Link
            key={item.to}
            to={item.to}
            className="group flex h-13 items-center gap-3 border-b px-6 hover:bg-stone data-[status=active]:border-graphite data-[status=active]:bg-graphite data-[status=active]:text-white"
          >
            <span
              aria-hidden="true"
              className="size-[9px] border border-ink-muted group-data-[status=active]:border-coral group-data-[status=active]:bg-coral"
            />
            {t(`nav.${item.key}`)}
          </Link>
        ))}
      </nav>
      <div className="mt-auto flex flex-col gap-3 border-t px-6 py-5">
        <div className="flex min-w-0 items-center gap-3">
          <span className="flex size-9 flex-none items-center justify-center bg-ink font-mono text-[13px] text-canvas">
            {initials(user.email)}
          </span>
          <span className="flex min-w-0 flex-col">
            <span className="truncate text-sm">{user.email}</span>
            <span className="text-xs uppercase text-ink-muted">{t("account.plan")}</span>
          </span>
        </div>
        <button
          type="button"
          disabled={logout.isPending}
          onClick={() => logout.mutate(undefined, { onSuccess: () => router.navigate({ to: "/login" }) })}
          className={cn("label-caps flex h-11 items-center justify-center border text-[13px] hover:bg-stone")}
        >
          {t("actions.signOut")}
        </button>
      </div>
    </aside>
  );
}
