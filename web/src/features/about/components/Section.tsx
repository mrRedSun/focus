import type { ReactNode } from "react";
import { Link } from "react-router";
import { cn } from "@/lib/utils";
import { sections, type SectionId } from "../sections";

export function Section({ id, lead, children }: { id: SectionId; lead: string; children: ReactNode }) {
  const title = sections.find((s) => s.id === id)?.title;
  return (
    <section aria-labelledby={id} className="grid gap-8 border-t pt-8">
      <div className="grid max-w-[44rem] gap-2">
        <h2 id={id} className="scroll-mt-28 text-lg font-semibold tracking-tight">
          {title}
        </h2>
        <p className="text-base leading-7">{lead}</p>
      </div>
      {children}
    </section>
  );
}

interface RowProps {
  title: string;
  /** The explanation, as paragraphs and lists. */
  text: ReactNode;
  /** A picture or cards next to the explanation. */
  visual: ReactNode;
  /** Below the visual; on very wide screens a third column. */
  aside?: ReactNode;
}

export function Row({ title, text, visual, aside }: RowProps) {
  return (
    <div className="grid items-start gap-x-12 gap-y-5 lg:grid-cols-[minmax(0,34rem)_minmax(0,1fr)] min-[140rem]:grid-cols-[34rem_minmax(0,1fr)_27rem]">
      <div className={cn("grid max-w-[34rem] gap-3 text-[0.9375rem] leading-7 [&_code]:text-[0.875em] [&_li]:pl-1 [&_ol]:grid [&_ol]:list-decimal [&_ol]:gap-2 [&_ol]:pl-5 [&_ul]:grid [&_ul]:list-disc [&_ul]:gap-2 [&_ul]:pl-5", aside && "lg:row-span-2 min-[140rem]:row-span-1")}>
        <h3 className="font-semibold">{title}</h3>
        {text}
      </div>
      <div className={aside ? "min-w-0" : "min-w-0 min-[140rem]:col-span-2"}>{visual}</div>
      {aside && <div className="min-w-0 lg:col-start-2 min-[140rem]:col-start-3">{aside}</div>}
    </div>
  );
}

export function PageLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="underline underline-offset-4">
      {children}
    </Link>
  );
}
