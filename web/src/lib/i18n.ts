import i18n from "i18next";
import { initReactI18next } from "react-i18next";
import { ALIAS_MAX, ALIAS_MIN, LOGIN_CODE_LENGTH, LOGIN_TTL_MINUTES, URL_MAX } from "./limits";

/*
 * Strings live in YAML, one folder per language and one file per
 * namespace, usually a feature:
 *
 *   src/locales/en/common.yml  -> namespace "common" (shared)
 *   src/locales/en/auth.yml    -> namespace "auth"
 *   src/locales/de/auth.yml    -> the same namespace in German
 *
 * A new file is picked up by the glob below; nothing else to register.
 */
const files = import.meta.glob<{ default: Record<string, unknown> }>("../locales/*/*.yml", { eager: true });

type Resources = Record<string, Record<string, Record<string, unknown>>>;

const resources: Resources = {};
for (const [path, mod] of Object.entries(files)) {
  const match = path.match(/locales\/([^/]+)\/([^/]+)\.yml$/);
  if (!match) continue;
  const [, lang, ns] = match;
  (resources[lang!] ??= {})[ns!] = mod.default;
}

export const SUPPORTED_LANGUAGES = Object.keys(resources);

void i18n.use(initReactI18next).init({
  resources,
  lng: navigator.language.split("-")[0],
  fallbackLng: "en",
  supportedLngs: SUPPORTED_LANGUAGES,
  defaultNS: "common",
  ns: Object.keys(resources.en ?? {}),
  interpolation: {
    escapeValue: false, // React escapes already
    // Limits any string can mention, as {{codeLength}} and so on.
    defaultVariables: {
      codeLength: LOGIN_CODE_LENGTH,
      loginMinutes: LOGIN_TTL_MINUTES,
      aliasMin: ALIAS_MIN,
      aliasMax: ALIAS_MAX,
      urlMax: URL_MAX.toLocaleString(),
    },
  },
});

export default i18n;
