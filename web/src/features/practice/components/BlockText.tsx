import { layoutText, lineHeight, strokeWidth } from "../effects/glyphs";
import { blockTextAttribute } from "../effects/paint";

interface Props {
  children: string;
  className?: string;
  /** Draws a thick edge behind the letters, to stay readable while things fly behind them. */
  outlined?: boolean;
}

/**
 * Text in the game's block lettering, as tall as the font size. It is a
 * picture: hidden from screen readers, so the same words belong in a label
 * or in hidden text next to it.
 */
export function BlockText({ children, className, outlined = false }: Props) {
  const { width, glyphs } = layoutText(children);
  const letters = glyphs.map((g, i) => <path key={i} d={g.path} transform={`translate(${g.x.toFixed(2)} 0)`} />);
  return (
    <svg
      {...{ [blockTextAttribute]: children }}
      viewBox={`0 ${String(-strokeWidth / 2)} ${width.toFixed(2)} ${String(lineHeight)}`}
      className={className ? `ar-block ${className}` : "ar-block"}
      aria-hidden
    >
      {outlined && <g className="ar-block-edge">{letters}</g>}
      {letters}
    </svg>
  );
}
