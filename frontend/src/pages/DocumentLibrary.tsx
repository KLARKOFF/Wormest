import { useEffect, useState } from "react";
import { NavLink } from "react-router";
import { api, type LibraryDocument } from "../api";

type Props = { active: boolean; revision: number };

const sizeFormat = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 1 });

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
        const items = await api.listDocuments("", controller.signal);
        if (controller.signal.aborted) return;
        setDocuments(items);
        if (items.some(pending)) {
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
  }, [active, retry, revision]);

  return (
    <div className="sidebar__section" hidden={!active}>
      {error && (
        <p className="notice notice--error" role="alert">
          {error}{" "}
          <button type="button" className="btn" onClick={() => setRetry(n => n + 1)}>Повторить</button>
        </p>
      )}
      {loading && <p className="sidebar__empty" role="status">Загрузка документов…</p>}
      {!loading && !error && documents.length === 0 && (
        <p className="sidebar__empty">
          Документов пока нет. Добавьте PDF или EPUB.
        </p>
      )}
      {documents.length > 0 && (
        <ul className="note-list">
          {documents.map((doc) => (
            <li className="document-row" key={doc.id}>
              <NavLink className="note-item" to={`/documents/${doc.id}`}>
                <span className="note-item__title">{doc.title}</span>
                <span className="note-item__meta">
                  {doc.kind.toUpperCase()} · {documentSize(doc.fileSize)}
                </span>
                {pending(doc) && <span className="note-item__meta">Текст индексируется…</span>}
                {doc.status === "failed" && <span className="note-item__meta">Текст недоступен. Поиск только по имени.</span>}
              </NavLink>
              <a className="download" href={api.documentDownloadUrl(doc.id)} download>Скачать</a>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
