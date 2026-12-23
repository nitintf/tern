const DEFAULT_AFTER_LOGIN = "/overview";

/**
 * Where to go after signing in. Only same-site paths are allowed, so a
 * crafted ?redirect=https://evil.example can't bounce users off-site.
 */
export function safeRedirect(target: string | undefined): string {
  if (!target || !target.startsWith("/") || target.startsWith("//") || target.startsWith("/\\")) {
    return DEFAULT_AFTER_LOGIN;
  }
  return target;
}
