import { useEffect, useState } from "react";
import { api, type LibraryDocument } from "../api";

type Props = { active: boolean; revision: number };

const sizeFormat = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 1 });
const matchLabels = {
  literal: "Буквальное совпадение",
  fulltext: "По словоформам",
  semantic: "По смыслу",
};

function documentSize(bytes: number) {
  if (bytes >= 1024 ** 2) return `${sizeFormat.format(bytes / 1024 ** 2)} МБ`;
  if (bytes >= 1024) return `${sizeFormat.format(bytes / 1024)} КБ`;
  return `${bytes} Б`;
}

function pending(doc: LibraryDocument) {
  return doc.status === "uploaded" || doc.status === "processing";
}

export function DocumentLibrary({ active, revision }: Props) {
  const [documents, setDocuments] = useState<LibraryDocument[]>([]);
  const [draftQuery, setDraftQuery] = useState("");
  const [query, setQuery] = useState("");
  const [retry, setRetry] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!active) return;
    const controller = new AbortController();
    let timer: number | undefined;
    setLoading(true);
    setError("");

    async function load() {
      try {
        const items = await api.listDocuments(query, controller.signal);
        if (controller.signal.aborted) return;
        setDocuments(items);
        if (!query && items.some(pending)) {
          timer = window.setTimeout(() => void load(), 5_000);
        }
      } catch (err) {
        if (controller.signal.aborted) return;
        setError(err instanceof Error ? err.message : "Не удалось загрузить документы");
      } finally {
        if (!controller.signal.aborted) setLoading(false);
      }
    }

    void load();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [active, query, retry, revision]);

  function search(next: string) {
    if (next === query) {
      setRetry((count) => count + 1);
    } else {
      setDocuments([]);
      setQuery(next);
    }
  }

  return (
    <div className="sidebar__section" hidden={!active}>
      <form className="note-search" role="search" onSubmit={(event) => {
        event.preventDefault();
        search(draftQuery.trim());
      }}>
        <label className="field">
          <span>Поиск по документам</span>
          <input type="search" value={draftQuery} maxLength={300}
            onChange={(event) => setDraftQuery(event.target.value)} />
        </label>
        <div className="note-search__actions">
          <button type="submit" className="btn">Найти</button>
          {query && <button type="button" className="btn btn--quiet" onClick={() => {
            setDraftQuery("");
            search("");
          }}>Сбросить</button>}
        </div>
      </form>

      {error && (
        <p className="notice notice--error" role="alert">
          {error}{" "}
          <button type="button" className="btn" onClick={() => search(query)}>Повторить</button>
        </p>
      )}
      {loading && <p className="sidebar__empty" role="status">{query ? "Ищу документы…" : "Загрузка документов…"}</p>}
      {!loading && !error && documents.length === 0 && (
        <p className="sidebar__empty">
          {query ? "По запросу ничего не найдено." : "Документов пока нет. Добавьте PDF или EPUB."}
        </p>
      )}
      {documents.length > 0 && (
        <ul className="note-list">
          {documents.map((doc) => (
            <li key={doc.id}>
              <a className="note-item" href={api.documentDownloadUrl(doc.id)} download>
                <span className="note-item__title">{doc.title}</span>
                <span className="note-item__meta">
                  {doc.kind.toUpperCase()} · {documentSize(doc.fileSize)} · Скачать
                </span>
                {doc.match && <span className="note-item__meta">{matchLabels[doc.match]}</span>}
                {doc.snippet && <span className="document-snippet">{doc.snippet}</span>}
                {pending(doc) && <span className="note-item__meta">Текст индексируется…</span>}
                {doc.status === "failed" && <span className="note-item__meta">Текст недоступен. Поиск только по имени.</span>}
              </a>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
