import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { Link, Outlet, useMatch, useNavigate, useOutletContext } from "react-router";
import { api, type LibraryDocument, type NoteSummary, type TagCount } from "../api";
import { useAuth } from "../auth";
import { FileImport } from "./FileImport";

type LayoutContext = {
  reloadNotes: () => Promise<void>;
  createNote: () => Promise<void>;
};

export function useLayout() {
  return useOutletContext<LayoutContext>();
}

const dateFormat = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "short" });
const sizeFormat = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 1 });

function documentSize(bytes: number) {
  if (bytes >= 1024 ** 2) return `${sizeFormat.format(bytes / 1024 ** 2)} МБ`;
  if (bytes >= 1024) return `${sizeFormat.format(bytes / 1024)} КБ`;
  return `${bytes} Б`;
}

/** Первая строка текста без markdown-разметки — для превью в списке. */
function previewLine(snippet: string): string {
  const line = snippet.split("\n").find((l) => l.trim() !== "") ?? "";
  return line.replace(/^[#>\-*\s]+/, "").replace(/[*_`]/g, "");
}

export function Layout() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const match = useMatch("/notes/:id");
  const activeId = match?.params.id;

  const [section, setSection] = useState<"notes" | "documents">("notes");
  const [documents, setDocuments] = useState<LibraryDocument[]>([]);
  const [documentsError, setDocumentsError] = useState("");
  const [documentsLoading, setDocumentsLoading] = useState(true);
  const [notes, setNotes] = useState<NoteSummary[]>([]);
  const [tags, setTags] = useState<TagCount[]>([]);
  const [tag, setTag] = useState("");
  const [draftQuery, setDraftQuery] = useState("");
  const [query, setQuery] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const requestId = useRef(0);
  const documentsRequestId = useRef(0);
  const filters = useRef({ tag, query });

  useLayoutEffect(() => {
    filters.current = { tag, query };
    requestId.current++;
    setLoading(true);
  }, [tag, query]);

  const reloadNotes = useCallback(async () => {
    const id = ++requestId.current;
    setLoading(true);
    const { tag, query } = filters.current;
    try {
      const [n, t] = await Promise.all([api.listNotes(tag, query), api.listTags()]);
      if (id !== requestId.current) return;
      setNotes(n);
      setTags(t);
      setError("");
    } catch (err) {
      if (id !== requestId.current) return;
      setError(err instanceof Error ? err.message : "Не удалось загрузить заметки");
    } finally {
      if (id === requestId.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void reloadNotes();
  }, [reloadNotes, tag, query]);

  const reloadDocuments = useCallback(async () => {
    const id = ++documentsRequestId.current;
    setDocumentsLoading(true);
    try {
      const items = await api.listDocuments();
      if (id !== documentsRequestId.current) return;
      setDocuments(items);
      setDocumentsError("");
    } catch (err) {
      if (id !== documentsRequestId.current) return;
      setDocumentsError(err instanceof Error ? err.message : "Не удалось загрузить документы");
    } finally {
      if (id === documentsRequestId.current) setDocumentsLoading(false);
    }
  }, []);

  useEffect(() => {
    if (section === "documents") void reloadDocuments();
  }, [section, reloadDocuments]);

  const onImported = useCallback(({ notes, documents }: { notes: number; documents: number }) => {
    if (notes > 0) void reloadNotes();
    if (documents > 0) void reloadDocuments();
  }, [reloadNotes, reloadDocuments]);

  // Если выбранный тег исчез (последнюю заметку с ним удалили), сбрасываем фильтр
  useEffect(() => {
    if (tag && !tags.some((t) => t.name === tag)) setTag("");
  }, [tag, tags]);

  const createNote = useCallback(async () => {
    const note = await api.createNote({ title: "", body: "", tags: tag ? [tag] : [] });
    setSection("notes");
    await reloadNotes();
    navigate(`/notes/${note.id}`);
  }, [navigate, reloadNotes, tag]);

  return (
    <div className={`shell ${activeId ? "shell--note-open" : ""}`}>
      <aside className="sidebar">
        <header className="sidebar__head">
          <Link to="/" className="brand">Wormest</Link>
          <button className="btn btn--primary" onClick={() => void createNote()}>
            Новая заметка
          </button>
        </header>

        <FileImport onImported={onImported} />

        <nav className="library-nav" aria-label="Материалы">
          <button type="button" className="tag" aria-pressed={section === "notes"}
            onClick={() => setSection("notes")}>Заметки</button>
          <button type="button" className="tag" aria-pressed={section === "documents"}
            onClick={() => setSection("documents")}>Документы</button>
        </nav>

        <div className="sidebar__section" hidden={section !== "notes"}>
          <form className="note-search" role="search" onSubmit={(event) => {
            event.preventDefault();
            const next = draftQuery.trim();
            if (next === query) void reloadNotes();
            else setQuery(next);
          }}>
            <label className="field">
              <span>Поиск по заметкам</span>
              <input type="search" value={draftQuery} maxLength={300}
                onChange={(event) => setDraftQuery(event.target.value)} />
            </label>
            <div className="note-search__actions">
              <button type="submit" className="btn">Найти</button>
              {query && <button type="button" className="btn btn--quiet" onClick={() => {
                setDraftQuery("");
                setQuery("");
              }}>Сбросить</button>}
            </div>
          </form>

          {tags.length > 0 && (
            <nav className="tags" aria-label="Фильтр по тегам">
              <button
                className="tag"
                aria-pressed={tag === ""}
                onClick={() => setTag("")}
              >
                Все
              </button>
              {tags.map((t) => (
                <button
                  key={t.name}
                  className="tag"
                  aria-pressed={tag === t.name}
                  onClick={() => setTag(tag === t.name ? "" : t.name)}
                >
                  {t.name} <span className="tag__count">{t.count}</span>
                </button>
              ))}
            </nav>
          )}

          {error && <p className="notice notice--error">{error}</p>}

          <ul className="note-list">
            {notes.map((n) => {
              const snippet = previewLine(query ? n.snippet.replace(/\s+/g, " ") : n.snippet);
              return (
                <li key={n.id}>
                  <Link
                    to={`/notes/${n.id}`}
                    className="note-item"
                    aria-current={n.id === activeId ? "page" : undefined}
                  >
                    <span className="note-item__title">
                      <span className="note-item__mark">{n.title || "Без названия"}</span>
                    </span>
                    <span className="note-item__meta">
                      <time dateTime={n.updatedAt}>{dateFormat.format(new Date(n.updatedAt))}</time>
                      {snippet && <span className="note-item__snippet">{snippet}</span>}
                    </span>
                  </Link>
                </li>
              );
            })}
          </ul>

          {loading && <p className="sidebar__empty" role="status">Загрузка заметок…</p>}

          {notes.length === 0 && !error && !loading && (
            <p className="sidebar__empty">
              {query
                ? "По запросу ничего не найдено."
                : tag ? `С тегом «${tag}» заметок нет.` : "Заметок пока нет. Создайте первую."}
            </p>
          )}
        </div>

        {section === "documents" && (
          <div className="sidebar__section">
            {documentsError && (
              <p className="notice notice--error" role="alert">
                {documentsError}{" "}
                <button type="button" className="btn" onClick={() => void reloadDocuments()}>Повторить</button>
              </p>
            )}
            {documentsLoading && <p className="sidebar__empty" role="status">Загрузка документов…</p>}
            {!documentsLoading && !documentsError && documents.length === 0 && (
              <p className="sidebar__empty">Документов пока нет. Добавьте PDF или EPUB.</p>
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
                    </a>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}

        <footer className="sidebar__foot">
          <span className="sidebar__user">{user?.displayName}</span>
          <button className="btn btn--quiet" onClick={() => void logout()}>Выйти</button>
        </footer>
      </aside>

      <main className="main">
        <Outlet context={{ reloadNotes, createNote } satisfies LayoutContext} />
      </main>
    </div>
  );
}
