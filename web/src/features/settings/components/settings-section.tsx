import type { ReactNode } from "react";

/** One settings block: title and blurb on the left, controls on the right. */
export function SettingsSection({ title, body, children }: { title: string; body: string; children: ReactNode }) {
  return (
    <section className="grid grid-cols-[320px_minmax(0,1fr)] border-b">
      <div className="border-r p-8">
        <h2 className="mb-2 text-[22px] tracking-[-0.44px]">{title}</h2>
        <p className="text-sm leading-normal text-ink-muted">{body}</p>
      </div>
      <div className="flex max-w-[720px] flex-col gap-5 p-8">{children}</div>
    </section>
  );
}
