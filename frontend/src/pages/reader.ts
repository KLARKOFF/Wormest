import type { SearchHit } from "../api";
import { nearest } from "./HitNavigation";

export type ReaderProps = {
  url: string;
  page: number;
  scale: number;
  hit?: SearchHit;
  onCount: (count: number) => void;
};

const compact = (s: string) => s.replace(/[\s\u00ad]/gu, "");

// Одно слово может лежать в нескольких элементах текстового слоя или тегах EPUB.
export function highlight(root: HTMLElement, hit: SearchHit) {
  const doc = root.ownerDocument;
  const walker = doc.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const runs: { node: Text; start: number; end: number }[] = [];
  let text = "";
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (node.parentElement?.closest("script,style,svg,[hidden]")) continue;
    const start = text.length;
    text += compact(node.nodeValue ?? "");
    if (text.length > start) runs.push({ node: node as Text, start, end: text.length });
  }
  const word = compact(hit.text);
  if (!word) return false;
  const before = compact(hit.before ?? "").slice(-32);
  const after = compact(hit.after ?? "").slice(0, 32);
  const context = nearest(text, before + word + after, Math.max(0, hit.offset - before.length));
  const from = context >= 0 ? context + before.length : nearest(text, word, hit.offset);
  if (from < 0) return false;
  const to = from + word.length;
  let first: HTMLElement | undefined;
  for (const { node, start, end } of runs) {
    if (end <= from || start >= to) continue;
    const indices = Array.from(node.data.matchAll(/[^\s\u00ad]/g), m => m.index);
    const range = doc.createRange();
    range.setStart(node, indices[Math.max(from - start, 0)]);
    range.setEnd(node, indices[Math.min(to, end) - start - 1] + 1);
    const mark = doc.createElement("mark");
    if (hit.modes[0] === "semantic") mark.className = "meaning";
    range.surroundContents(mark);
    first ??= mark;
  }
  first?.scrollIntoView({ block: "center", inline: "nearest" });
  return !!first;
}
