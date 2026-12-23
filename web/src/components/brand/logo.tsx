import { cn } from "@/lib/utils";

/** The Tern mark: a swept-wing T on a coral tile. */
export function LogoMark({ className, label = "Tern" }: { className?: string; label?: string }) {
  return (
    <svg viewBox="0 0 128 128" role="img" aria-label={label} className={cn("size-7", className)}>
      <rect width="128" height="128" rx="28" fill="#e8553a" />
      <g fill="#ffffff" transform="translate(0 -3)">
        <path d="M16 30 L64 44 L112 30 L100 50 L64 60 L28 50 Z" />
        <path d="M55 56 H73 V106 L64 95 L55 106 Z" />
      </g>
    </svg>
  );
}

/** The mark and the "tern" wordmark, as used in the navbar and sidebar. */
export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2.5 text-xl tracking-[-0.6px]", className)}>
      <LogoMark label="" />
      tern
    </span>
  );
}
