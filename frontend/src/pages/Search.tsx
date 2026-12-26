import { useEffect, useState } from "react";
import { Link } from "react-router";
import { api, type Mode, type SearchHit, type SearchResponse, type SearchResult, type TagCount } from "../api";

export const labels = {
  literal: "Точный",
  fulltext: "По словоформам",
  semantic: "Семантический",
};
const modes = Object.keys(labels) as Mode[];

export function hitLabel(hit: SearchHit, kind: SearchResult["kind"]) {
  const place = hit.inTitle ? "Заголовок" : hit.page ? `${kind === "pdf" ? "Стр." : "Глава"} ${hit.page}` : "";
  return [...hit.modes.map(mode => labels[mode]), place].filter(Boolean).join(" · ");
}

function Result({ item }: { item: SearchResult }) {
  const [expanded, setExpanded] = useState(false);
  const path = `/${item.kind === "note" ? "notes" : "documents"}/${item.id}`;
  const preview = new Set(modes.map(mode => item.hits.findIndex(hit => hit.modes.includes(mode))));
  const visible = item.hits.filter((_, i) => preview.has(i));
  return (
    <article className="result">
      <div className="result-heading">
        <Link to={path} state={{ hit: 0 }}>{item.title || "Без названия"}</Link>
        <small>{item.kind === "note" ? "Заметка" : item.kind.toUpperCase()}</small>
      </div>
      {item.hits.map((hit, i) => {
        if (!expanded && !preview.has(i)) return null;
        const semantic = hit.modes[0] === "semantic";
        return (
          <Link className="passage" key={i} to={path} state={{ hit: i }}>
            <small>{hitLabel(hit, item.kind)}</small>
            <span>{hit.before}<mark className={semantic ? "meaning" : ""}>
              {hit.text.length > 360 ? `${hit.text.slice(0, 360)}…` : hit.text}
            </mark>{hit.text.length <= 360 && hit.after}</span>
          </Link>
        );
      })}
      {item.hits.length > visible.length &&
        <button className="btn btn--quiet" onClick={() => setExpanded(!expanded)} aria-expanded={expanded}>
          {expanded ? "Свернуть" : `Ещё фрагментов: ${item.hits.length - visible.length}`}
        </button>}
      {item.truncated && <small>Показано до 50 совпадений каждого типа.</small>}
    </article>
  );
}

type Props = {
  tags: TagCount[];
  results?: SearchResponse;
  setResults: (results?: SearchResponse) => void;
};

export function Search({ tags, results, setResults }: Props) {
  const [draft, setDraft] = useState("");
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(modes);
  const [scope, setScope] = useState("");
  const [tag, setTag] = useState("");
  const [retry, setRetry] = useState(0);
  const [error, setError] = useState("");

  useEffect(() => {
    setResults(undefined);
    setError("");
    if (!query) return;
    const controller = new AbortController();
    const params = new URLSearchParams({ q: query, modes: active.join(","), scope, tag });
    api.search(params, controller.signal).then(data => {
      if (controller.signal.aborted) return;
      for (const item of data.items) {
        item.hits.sort((a, b) => Number(!!b.inTitle) - Number(!!a.inTitle)
          || (a.page ?? 0) - (b.page ?? 0) || a.offset - b.offset);
      }
      setResults(data);
    }).catch(err => {
      if (!controller.signal.aborted) setError(err.message);
    });
    return () => controller.abort();
  }, [active, query, retry, scope, tag, setResults]);

  return (
    <div className={`search-page ${!query ? "search-page--idle" : ""}`}>
      <h1>Поиск по библиотеке</h1>
      <form role="search" onSubmit={event => {
        event.preventDefault();
        if (draft.trim() === query) setRetry(n => n + 1);
        setQuery(draft.trim());
      }}>
        <div className="query-bar">
          <input type="search" id="library-search" maxLength={300} value={draft}
            aria-label="Поиск по библиотеке" placeholder="Введите цитату или опишите мысль…"
            onChange={event => {
              setDraft(event.target.value);
              if (!event.target.value) setQuery("");
            }} />
          <button type="submit" className="btn btn--primary" disabled={!draft.trim()}>Найти</button>
        </div>
        <div className="search-filters">
          <select aria-label="Где искать" value={scope} onChange={e => { setScope(e.target.value); setTag(""); }}>
            <option value="">Вся библиотека</option>
            <option value="notes">Заметки</option>
            <option value="documents">Документы</option>
          </select>
          {scope === "notes" && tags.length > 0 &&
            <select aria-label="Тег заметки" value={tag} onChange={e => setTag(e.target.value)}>
              <option value="">Все теги</option>
              {tags.map(t => <option key={t.name}>{t.name}</option>)}
            </select>}
          <div className="modes" role="group" aria-label="Режимы поиска">
            {modes.map(mode => {
              const selected = active.includes(mode);
              const last = selected && active.length === 1;
              return <button key={mode} type="button" className="tag" aria-pressed={selected}
                disabled={last} title={last ? "Оставьте хотя бы один режим" : undefined}
                onClick={() => setActive(selected ? active.filter(m => m !== mode) : [...active, mode])}>
                {selected && <span aria-hidden="true">✓ </span>}{labels[mode]}
              </button>;
            })}
          </div>
        </div>
        <details className="search-help">
          <summary>Как работают режимы?</summary>
          <p>Выберите один или несколько режимов. Достаточно совпадения в любом из них.</p>
          <p><b>Точный</b> ищет фразу целиком, без учёта регистра.</p>
          <p><b>По словоформам</b> найдёт «о реке» по запросу «река». Порядок слов не важен.</p>
          <p><b>Семантический</b> ищет близкие по смыслу отрывки, даже если слова другие. Для этого нужна локальная модель и готовый индекс.</p>
        </details>
      </form>
      {error && <p className="notice notice--error" role="alert">{error}</p>}
      {query && !results && !error && <p role="status">Ищу…</p>}
      {results?.indexing && <p className="notice notice--conflict" role="status">
        Часть материалов ещё индексируется. Повторите поиск позже, чтобы увидеть новые совпадения.
      </p>}
      {results?.semanticUnavailable && <p className="notice notice--conflict" role="status">
        Семантический поиск временно недоступен. {active.length > 1 ? "Показаны совпадения из остальных выбранных режимов." : "Попробуйте позже или включите другой режим."}
      </p>}
      {results && !(active.length === 1 && results.semanticUnavailable) && <>
        <p role="status" className="result-count">
          {results.items.length ? `Найдено материалов: ${results.items.length}${results.truncated ? "+" : ""}` : "Ничего не найдено"} · «{query}»
        </p>
        {results.items.map(item => <Result key={`${item.kind}:${item.id}`} item={item} />)}
      </>}
    </div>
  );
}
