/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** The domain short links are shown on, such as tern.li. */
  readonly VITE_SHORT_DOMAIN?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
