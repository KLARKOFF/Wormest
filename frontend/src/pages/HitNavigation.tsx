import { useState } from "react";
import { Link, useLocation } from "react-router";
import { useLayout } from "./Layout";
import { hitLabel } from "./Search";

export function useHits() {
  const { result } = useLayout();
  const location = useLocation();
  const [index, setIndex] = useState<number>(location.state?.hit ?? 0);
  const hit = result?.hits[index];
  if (!result || !hit) return { hit: undefined, bar: null };
  const count = result.hits.length;
  const bar = (
    <div className="hit-bar">
      <Link to="/">← К результатам</Link>
      <span role="status">{hitLabel(hit, result.kind)} · {index + 1} из {count}{result.truncated && "+"}</span>
      <div>
        <button className="btn" aria-label="Предыдущий фрагмент" disabled={count < 2}
          onClick={() => setIndex((index + count - 1) % count)}>↑</button>
        <button className="btn" aria-label="Следующий фрагмент" disabled={count < 2}
          onClick={() => setIndex((index + 1) % count)}>↓</button>
        <button className="btn btn--quiet" aria-label="Снять подсветку" onClick={() => setIndex(-1)}>×</button>
      </div>
    </div>
  );
  return { hit, bar };
}

// PostgreSQL считает символы, а CodeMirror и DOM используют позиции UTF-16.
export function nearest(text: string, word: string, offset: number) {
  const expected = Array.from(text).slice(0, offset).join("").length;
  if (!word) return -1;
  const next = text.indexOf(word, expected);
  const prev = text.lastIndexOf(word, expected);
  return prev < 0 || (next >= 0 && next - expected < expected - prev) ? next : prev;
}
