import { useTranslation } from "react-i18next";
import { GitHubIcon, GoogleIcon } from "@/components/brand/provider-icons";
import { oauthLoginUrl } from "../api/auth.api";

const linkClass =
  "label-caps flex h-12 items-center justify-center gap-3 border border-hairline bg-canvas hover:bg-stone";

/**
 * Full-page links, not fetches: the provider's login page has to open in
 * the browser, and it redirects back to the API's callback.
 */
export function OAuthButtons() {
  const { t } = useTranslation("auth");
  return (
    <div className="grid grid-cols-2 [&>a+a]:border-l-0">
      <a className={linkClass} href={oauthLoginUrl("google")} aria-label={t("oauth.google")}>
        <GoogleIcon />
        {t("oauth.googleShort")}
      </a>
      <a className={linkClass} href={oauthLoginUrl("github")} aria-label={t("oauth.github")}>
        <GitHubIcon />
        {t("oauth.githubShort")}
      </a>
    </div>
  );
}
