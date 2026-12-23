import { cn } from "@/lib/utils";
import { displayShortUrl } from "../utils/format";

/** "tern.li/" in muted mono, then the code. */
export function ShortLink({ url, muted, className }: { url: string; muted?: boolean; className?: string }) {
  const [domain, ...rest] = displayShortUrl(url).split("/");
  return (
    <span className={cn("font-mono", className)}>
      <span className="text-ink-muted">{domain}/</span>
      <span className={muted ? "text-ink-muted" : "text-ink"}>{rest.join("/")}</span>
    </span>
  );
}
