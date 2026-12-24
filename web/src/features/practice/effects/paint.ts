// Copies a wall from the page onto a canvas, so that the pieces that fly
// away carry the real question: every block text, image and marked box inside
// the wall is drawn where the player just saw it.
import { layoutText, lineHeight, strokeWidth } from "./glyphs";

/** Marks an svg whose text the painter should draw; the value is the text. */
export const blockTextAttribute = "data-block-text";

/** Marks an element whose background colour belongs to the picture. */
export const paintedBoxAttribute = "data-painted";

const maxSide = 900;

export function paintWall(wall: HTMLElement): HTMLCanvasElement | null {
  const box = wall.getBoundingClientRect();
  if (box.width === 0 || box.height === 0) return null;
  const canvas = document.createElement("canvas");
  const k = Math.min(1, maxSide / box.width);
  canvas.width = Math.round(box.width * k);
  canvas.height = Math.round(box.height * k);
  const ctx = canvas.getContext("2d");
  if (!ctx) return null;
  ctx.scale(k, k);
  const style = getComputedStyle(wall);
  ctx.fillStyle = style.backgroundColor;
  ctx.fillRect(0, 0, box.width, box.height);
  ctx.strokeStyle = style.borderTopColor;
  ctx.lineWidth = 2 * parseFloat(style.borderTopWidth || "0");
  if (ctx.lineWidth > 0) ctx.strokeRect(0, 0, box.width, box.height);

  for (const el of wall.querySelectorAll(`svg[${blockTextAttribute}], img, [${paintedBoxAttribute}]`)) {
    const r = el.getBoundingClientRect();
    if (r.width === 0) continue;
    if (el.hasAttribute(paintedBoxAttribute)) {
      ctx.fillStyle = getComputedStyle(el).backgroundColor;
      ctx.fillRect(r.x - box.x, r.y - box.y, r.width, r.height);
      continue;
    }
    if (el instanceof HTMLImageElement) {
      if (el.complete && el.naturalWidth > 0) ctx.drawImage(el, r.x - box.x, r.y - box.y, r.width, r.height);
      continue;
    }
    const scale = r.height / lineHeight;
    ctx.save();
    ctx.translate(r.x - box.x, r.y - box.y + (strokeWidth / 2) * scale);
    ctx.scale(scale, scale);
    ctx.strokeStyle = getComputedStyle(el).color;
    ctx.lineWidth = strokeWidth;
    ctx.lineCap = "square";
    ctx.miterLimit = 2;
    for (const g of layoutText(el.getAttribute(blockTextAttribute) ?? "").glyphs) {
      ctx.save();
      ctx.translate(g.x, 0);
      ctx.stroke(new Path2D(g.path));
      ctx.restore();
    }
    ctx.restore();
  }
  return canvas;
}
