import type { ReactNode } from "react";

/** A form-level error, above the fields. */
export function FormAlert({ children }: { children: ReactNode }) {
  return (
    <p role="alert" className="border border-destructive bg-[#f6e3df] px-4 py-3 text-sm text-destructive">
      {children}
    </p>
  );
}
