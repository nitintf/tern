import { Outlet } from "@tanstack/react-router";
import { AppSidebar } from "./app-sidebar";

/**
 * The signed-in frame: sidebar on the left, the page on the right. It is
 * exactly one window tall: the sidebar and each page's top bar stay put,
 * and only the page body (its .page-scroll wrapper) scrolls.
 */
export function AppShell() {
  return (
    <div className="mx-auto flex h-dvh w-[calc(100%-48px)] max-w-[1560px] overflow-hidden border-x">
      <AppSidebar />
      <main className="flex min-h-0 min-w-0 flex-1 flex-col">
        <Outlet />
      </main>
    </div>
  );
}
