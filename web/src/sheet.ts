import type { Card } from "./api";
import { code, money } from "./format";

/** One card of a picture to share: what is written under it. */
export interface SheetItem {
  card: Card;
  price: number | null;
  /** Second line: "×2 · Foil · EN". Empty = the name of the card. */
  caption?: string;
  /** Written in place of the price: "×3" on a deck list. */
  tag?: string;
}

const MAX_AREA = 16_000_000; // phones refuse to draw a larger canvas

/** Where everything goes on the picture, in pixels before scaling. */
export function sheetLayout(count: number, maxCols: number) {
  const tile = 240;
  const gap = 18;
  const pad = 36;
  const header = 132;
  const text = 62;
  const cols = Math.max(1, Math.min(maxCols, count));
  const rows = Math.ceil(count / cols);
  const cell = Math.round((tile * 88) / 63) + text + gap;
  const width = pad * 2 + cols * tile + (cols - 1) * gap;
  const height = header + rows * cell + pad;
  const scale = width * height > MAX_AREA ? Math.sqrt(MAX_AREA / (width * height)) : 1;
  const at = (i: number) => ({ x: pad + (i % cols) * (tile + gap), y: header + Math.floor(i / cols) * cell });
  return { tile, gap, pad, header, text, cols, rows, cell, width, height, scale, at };
}

function load(src: string): Promise<HTMLImageElement | null> {
  return new Promise((resolve) => {
    if (!src) return resolve(null);
    const img = new Image();
    if (/^https?:/.test(src)) img.crossOrigin = "anonymous"; // a picture from elsewhere must allow being copied, or it is skipped
    img.onload = () => resolve(img);
    img.onerror = () => resolve(null);
    img.src = src;
  });
}

function fit(ctx: CanvasRenderingContext2D, text: string, width: number): string {
  if (ctx.measureText(text).width <= width) return text;
  let t = text;
  while (t.length > 1 && ctx.measureText(t + "…").width > width) t = t.slice(0, -1);
  return t + "…";
}

/** Draws the cards as one PNG: a title, then each card with its number, its price and a caption. */
export async function sheetPng(title: string, subtitle: string, items: SheetItem[], maxCols = 6): Promise<Blob> {
  const l = sheetLayout(items.length, maxCols);
  const sans = '"Inter Variable", Inter, system-ui, sans-serif';
  const mono = '"JetBrains Mono", ui-monospace, monospace';
  await Promise.all([document.fonts.load(`600 34px ${sans}`), document.fonts.load(`500 17px ${mono}`)]).catch(() => undefined);
  // The thumbnail first, the full picture when there is none or it does not load.
  const pictures = await Promise.all(items.map(async (it) => (await load(it.card.thumb)) ?? (await load(it.card.img))));

  const canvas = document.createElement("canvas");
  canvas.width = Math.round(l.width * l.scale);
  canvas.height = Math.round(l.height * l.scale);
  const ctx = canvas.getContext("2d")!;
  ctx.scale(l.scale, l.scale);
  ctx.fillStyle = "#0c0e12";
  ctx.fillRect(0, 0, l.width, l.height);
  ctx.textBaseline = "alphabetic";

  const inner = l.width - l.pad * 2;
  ctx.fillStyle = "#e6e9ef";
  ctx.font = `600 34px ${sans}`;
  ctx.fillText(fit(ctx, title, inner), l.pad, 64);
  ctx.fillStyle = "#8a93a3";
  ctx.font = `400 18px ${sans}`;
  ctx.fillText(fit(ctx, subtitle, inner), l.pad, 96);
  ctx.fillStyle = "#232a36";
  ctx.fillRect(l.pad, 112, inner, 1);

  const h = Math.round((l.tile * 88) / 63);
  items.forEach((it, i) => {
    const { x, y } = l.at(i);
    const img = pictures[i];
    ctx.save();
    ctx.beginPath();
    ctx.roundRect(x, y, l.tile, h, 11);
    ctx.clip();
    ctx.fillStyle = "#141820";
    ctx.fillRect(x, y, l.tile, h);
    if (img) {
      // Cover the pocket, like the thumbnails of the app.
      const r = Math.max(l.tile / img.naturalWidth, h / img.naturalHeight);
      const w = img.naturalWidth * r;
      const hh = img.naturalHeight * r;
      ctx.drawImage(img, x + (l.tile - w) / 2, y + (h - hh) / 2, w, hh);
    } else {
      ctx.fillStyle = "#8a93a3";
      ctx.font = `500 16px ${sans}`;
      ctx.textAlign = "center";
      ctx.fillText(fit(ctx, it.card.name, l.tile - 24), x + l.tile / 2, y + h / 2);
      ctx.textAlign = "left";
    }
    ctx.restore();

    ctx.font = `500 17px ${mono}`;
    ctx.fillStyle = "#e6e9ef";
    ctx.fillText(code(it.card.set, it.card.number), x + 2, y + h + 26);
    ctx.fillStyle = "#c89b3c";
    ctx.textAlign = "right";
    ctx.fillText(it.tag ?? money(it.price), x + l.tile - 2, y + h + 26);
    ctx.textAlign = "left";
    ctx.fillStyle = "#8a93a3";
    ctx.font = `400 15px ${sans}`;
    ctx.fillText(fit(ctx, it.caption || it.card.name, l.tile - 4), x + 2, y + h + 49);
  });

  return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error("L'image n'a pas pu être créée."))), "image/png"));
}

/** Hands the picture to the phone's share sheet when there is one, and saves it as a file otherwise. */
export async function sharePng(blob: Blob, name: string): Promise<"shared" | "saved"> {
  const file = new File([blob], name, { type: "image/png" });
  if (navigator.canShare?.({ files: [file] })) {
    try {
      await navigator.share({ files: [file] });
      return "shared";
    } catch (e) {
      if ((e as Error).name === "AbortError") return "shared"; // closed by the person: nothing more to do
    }
  }
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
  return "saved";
}

/** A file name from a title: "Mes alt" -> "mes-alt.png". */
export const pngName = (title: string) =>
  (title.normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || "riftbound") + ".png";
