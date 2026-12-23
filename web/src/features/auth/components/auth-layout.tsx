import { Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Logo } from "@/components/brand/logo";
import { AuthPanel } from "./auth-panel";

/**
 * The bordered frame, top bar and graphite panel around the auth forms.
 * It is one window tall and never scrolls the page; on a very short
 * window only the form column scrolls.
 */
export function AuthLayout({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <div className="mx-auto flex h-dvh w-[calc(100%-48px)] max-w-[1560px] flex-col overflow-hidden border-x">
      <nav aria-label="Main" className="flex h-15 flex-none items-stretch border-b">
        <Link to="/" className="flex items-center border-r px-6">
          <Logo />
        </Link>
        <Link to="/" className="label-caps ml-auto flex items-center gap-2 border-l px-8 hover:bg-stone">
          <ArrowLeft className="size-4" aria-hidden="true" />
          {t("actions.backToSite")}
        </Link>
      </nav>
      <div className="flex min-h-0 flex-1">
        <AuthPanel />
        <main className="flex min-w-0 flex-[1_1_480px] justify-center overflow-y-auto px-8 py-8 [&>*]:my-auto">{children}</main>
      </div>
    </div>
  );
}
