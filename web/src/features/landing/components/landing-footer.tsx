import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { Logo } from "@/components/brand/logo";
import { REPO_URL } from "@/lib/config";

const link = "py-1.5 leading-[20.8px] hover:underline underline-offset-4";

export function LandingFooter() {
  const { t } = useTranslation("landing");
  return (
    <footer>
      <div className="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] border-b">
        <div className="flex flex-col gap-5 p-8">
          <Logo className="text-xl" />
          <p className="max-w-[380px] leading-[20.8px] text-ink-muted">{t("footer.about")}</p>
        </div>
        <Column title={t("footer.product")}>
          <a href="#deploy" className={link}>{t("footer.cloud")}</a>
          <a href="#deploy" className={link}>{t("footer.selfHosting")}</a>
          <a href="#product" className={link}>{t("footer.features")}</a>
        </Column>
        <Column title={t("footer.resources")}>
          <a href={REPO_URL} className={link}>{t("footer.docs")}</a>
          <a href={REPO_URL} className={link}>{t("footer.api")}</a>
          <a href={REPO_URL} className={link}>{t("footer.github")}</a>
        </Column>
        <Column title={t("footer.account")}>
          <Link to="/login" className={link}>{t("footer.signIn")}</Link>
          <Link to="/signup" className={link}>{t("footer.signUp")}</Link>
        </Column>
      </div>
      <div className="flex flex-wrap gap-x-8 gap-y-2 px-8 py-5 text-sm text-ink-muted">
        <span className="mr-auto">{t("footer.tagline")}</span>
        <a href={REPO_URL}>{REPO_URL.replace("https://", "")}</a>
      </div>
    </footer>
  );
}

function Column({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex flex-col border-l p-8">
      <p className="label-caps mb-4 text-ink-muted">{title}</p>
      {children}
    </div>
  );
}
