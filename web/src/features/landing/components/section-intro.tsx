/** The pinstriped heading row that opens each landing section. */
export function SectionIntro({ kicker, title, body }: { kicker: string; title: string; body: string }) {
  return (
    <div className="pinstripe grid grid-cols-[repeat(auto-fit,minmax(320px,1fr))] items-end gap-8 border-b px-8 pt-20 pb-11">
      <div>
        <p className="kicker mb-7">{kicker}</p>
        <h2 className="max-w-[620px] text-[40px] leading-12 tracking-[-0.8px]">{title}</h2>
      </div>
      <p className="max-w-[520px] text-[19px] leading-[26.6px] text-ink-muted">{body}</p>
    </div>
  );
}
