import type { QueryClient } from "@tanstack/react-query";
import { ReactQueryDevtools } from "@tanstack/react-query-devtools";
import { createRootRouteWithContext, Link, Outlet } from "@tanstack/react-router";
import { TanStackRouterDevtools } from "@tanstack/react-router-devtools";
import { useTranslation } from "react-i18next";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";

export type RouterContext = { queryClient: QueryClient };

export const Route = createRootRouteWithContext<RouterContext>()({
  component: Root,
  notFoundComponent: NotFound,
});

function Root() {
  return (
    <TooltipProvider delayDuration={300}>
      <Outlet />
      <Toaster position="top-center" />
      {import.meta.env.DEV && (
        <>
          <ReactQueryDevtools buttonPosition="bottom-right" />
          <TanStackRouterDevtools position="bottom-right" toggleButtonProps={{ style: { marginRight: 56 } }} />
        </>
      )}
    </TooltipProvider>
  );
}

function NotFound() {
  const { t } = useTranslation();
  return (
    <div className="mx-auto flex min-h-screen w-[calc(100%-48px)] max-w-[1560px] flex-col items-start justify-center gap-5 border-x px-16">
      <p className="kicker">404</p>
      <h1 className="text-[51px] leading-[61.2px] tracking-[-1.02px]">{t("errors.notFoundTitle")}</h1>
      <p className="text-[19px] text-ink-muted">{t("errors.notFoundBody")}</p>
      <Link to="/links" className="label-caps flex h-14 items-center bg-coral px-7 hover:bg-[#d9482e]">
        {t("errors.goHome")}
      </Link>
    </div>
  );
}
