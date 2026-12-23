import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { Logo } from "@/components/brand/logo";
import { meQueryOptions } from "@/features/auth";
import { REPO_URL } from "@/lib/config";
import { GitHubIcon } from "@/components/brand/provider-icons";

const SECTIONS = [
  { href: "#product", key: "product" },
  { href: "#deploy", key: "cloud" },
  { href: "#deploy", key: "selfHost" },
  { href: "#open", key: "docs" },
] as const;

const cell = "flex items-center px-8 py-5 hover:bg-stone";

/** The landing page's top bar. A signed-in visitor gets a dashboard link. */
export function LandingNav() {
  const { t } = useTranslation("landing");
  const { data: user } = useQuery(meQueryOptions());

  return (
    <nav aria-label={t("nav.label")} className="flex min-h-15 flex-wrap items-stretch border-b text-sm uppercase">
      <a href="#top" className="flex w-[198px] items-center border-r px-6 normal-case">
        <Logo />
      </a>
      <div className="flex flex-1 flex-wrap max-md:hidden">
        {SECTIONS.map((s) => (
          <a key={s.key} href={s.href} className={cell}>
            {t(`nav.${s.key}`)}
          </a>
        ))}
      </div>
      <div className="ml-auto flex">
        <a
          href={REPO_URL}
          aria-label={t("nav.github")}
          className="flex w-15 items-center justify-center border-l hover:bg-stone"
        >
          <GitHubIcon className="size-5" />
        </a>
        {user ? (
          <Link to="/overview" className="flex w-[186px] items-center justify-center bg-coral text-ink hover:bg-[#d9482e]">
            {t("nav.dashboard")}
          </Link>
        ) : (
          <>
            <Link to="/login" className={`${cell} border-l`}>
              {t("nav.signIn")}
            </Link>
            <Link to="/signup" className="flex w-[186px] items-center justify-center bg-coral text-ink hover:bg-[#d9482e]">
              {t("nav.getStarted")}
            </Link>
          </>
        )}
      </div>
    </nav>
  );
}
