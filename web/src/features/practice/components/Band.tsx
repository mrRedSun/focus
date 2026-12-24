import { BlockText } from "./BlockText";

/** A label across the top of the wall. */
export function Band({ tone, children }: { tone: "miss" | "calm" | "last"; children: string }) {
  return (
    <p className="ar-band" data-tone={tone} data-painted>
      <span className="sr-only">{children}</span>
      <BlockText>{children}</BlockText>
    </p>
  );
}
