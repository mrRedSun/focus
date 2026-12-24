import { layoutText, lineHeight, strokeWidth } from "../effects/glyphs";
import { blockTextAttribute } from "../effects/paint";

/**
 * Text in the game's block lettering, as tall as the font size. It is a
 * picture: hidden from screen readers, so the same words belong in a label
 * or in hidden text next to it.
 */
export function BlockText({ children, className }: { children: string; className?: string }) {
  const { width, glyphs } = layoutText(children);
  return (
    <svg
      {...{ [blockTextAttribute]: children }}
      viewBox={`0 ${String(-strokeWidth / 2)} ${width.toFixed(2)} ${String(lineHeight)}`}
      className={className ? `ar-block ${className}` : "ar-block"}
      aria-hidden
    >
      {glyphs.map((g, i) => (
        <path key={i} d={g.path} transform={`translate(${g.x.toFixed(2)} 0)`} />
      ))}
    </svg>
  );
}
