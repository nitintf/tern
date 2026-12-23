import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { PageHead } from "@/components/layout/page-head";
import { TopBar } from "@/components/layout/top-bar";
import { ProfileFields } from "./profile-fields";
import { SessionsList } from "./sessions-list";
import { SettingsSection } from "./settings-section";
import { SignInMethods } from "./sign-in-methods";
import { SignOutEverywhere } from "./sign-out-everywhere";

export function SettingsPage({ search }: { search?: ReactNode }) {
  const { t } = useTranslation("settings");
  return (
    <>
      <TopBar>{search}</TopBar>
      <div className="page-scroll">
        <PageHead kicker={t("kicker")} title={t("title")} description={t("subtitle")} />
        <SettingsSection title={t("profile.title")} body={t("profile.body")}>
          <ProfileFields />
        </SettingsSection>
        <SettingsSection title={t("signIn.title")} body={t("signIn.body")}>
          <SignInMethods />
        </SettingsSection>
        <SettingsSection title={t("sessions.title")} body={t("sessions.body")}>
          <SessionsList />
          <SignOutEverywhere />
        </SettingsSection>
      </div>
    </>
  );
}
