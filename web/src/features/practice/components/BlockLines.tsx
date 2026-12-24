import { breakLines } from "../effects/glyphs";
import { BlockText } from "./BlockText";

interface Props {
  children: string;
  /** The room for the text, in percent of the container's width and height. */
  width: number;
  height: number;
  className?: string;
}

/** Width to height of the face of a wall, about; only the choice of the lines depends on it. */
const faceRatio = 1.6;

/** Block lettering of any length: broken into lines and as large as the room allows. */
export function BlockLines({ children, width, height, className }: Props) {
  const block = breakLines(children, (width / height) * faceRatio);
  return (
    <div
      className={className ? `ar-lines ${className}` : "ar-lines"}
      style={{ fontSize: `min(${(width / block.width).toFixed(2)}cqw, ${(height / block.height).toFixed(2)}cqh)`, gap: `${String(block.gap)}em` }}
    >
      {block.lines.map((line) => (
        <BlockText key={line}>{line}</BlockText>
      ))}
    </div>
  );
}
