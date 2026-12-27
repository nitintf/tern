import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Link, useRouter } from "@tanstack/react-router";
import { ChevronsUpDown, LogOut, Settings } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Logo } from "@/components/brand/logo";
import { logoutMutationOptions, useCurrentUser } from "@/features/auth";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";

const NAV = [
  { to: "/overview", key: "overview" },
  { to: "/links", key: "links" },
  { to: "/analytics", key: "analytics" },
  { to: "/settings", key: "settings" },
] as const;

function initials(email: string) {
  return email.slice(0, 2).toUpperCase();
}

/** The part of an address before the @, which is what fits in the sidebar; the menu shows all of it. */
function localPart(email: string) {
  return email.split("@")[0] || email;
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
      <div className="mt-auto border-t p-3">
        <DropdownMenu>
          <DropdownMenuTrigger className="flex w-full min-w-0 items-center gap-3 p-2.5 text-left outline-none hover:bg-stone focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ink data-[state=open]:bg-stone">
            <Avatar className="size-9">
              <AvatarFallback>{initials(user.email)}</AvatarFallback>
            </Avatar>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate text-sm" title={user.email}>
                {localPart(user.email)}
              </span>
              <span className="text-[11px] uppercase text-ink-muted">{t("account.plan")}</span>
            </span>
            <ChevronsUpDown className="size-4 flex-none text-ink-muted" aria-hidden="true" />
          </DropdownMenuTrigger>
          <DropdownMenuContent side="top" align="start" className="w-[var(--radix-dropdown-menu-trigger-width)] min-w-56">
            <DropdownMenuLabel className="flex flex-col gap-0.5 px-4 py-3 font-normal">
              <span className="text-[11px] uppercase text-ink-muted">{t("account.signedInAs")}</span>
              <span className="truncate text-sm">{user.email}</span>
            </DropdownMenuLabel>
            <DropdownMenuSeparator className="m-0" />
            <DropdownMenuItem asChild>
              <Link to="/settings">
                <Settings aria-hidden="true" />
                {t("nav.settings")}
              </Link>
            </DropdownMenuItem>
            <DropdownMenuItem
              disabled={logout.isPending}
              onSelect={() => logout.mutate(undefined, { onSuccess: () => router.navigate({ to: "/login" }) })}
            >
              <LogOut aria-hidden="true" />
              {t("actions.signOut")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </aside>
  );
}
