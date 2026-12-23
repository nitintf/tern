import { useTranslation } from "react-i18next";
import { PageHead } from "@/components/layout/page-head";
import { Breadcrumbs, TopBar } from "@/components/layout/top-bar";
import { CreateLinkForm } from "./create-link-form";

export function CreateLinkPage() {
  const { t } = useTranslation("links");
  return (
    <>
      <TopBar>
        <Breadcrumbs items={[{ label: t("detail.breadcrumb"), to: "/links" }, { label: t("create.breadcrumb") }]} />
      </TopBar>
      <div className="page-scroll">
        <PageHead kicker={t("create.kicker")} title={t("create.title")} description={t("create.subtitle")} />
        <CreateLinkForm />
      </div>
    </>
  );
}
