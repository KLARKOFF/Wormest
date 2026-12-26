import { lazy, Suspense, useEffect, useState } from "react";
import { Link, useParams } from "react-router";
import { api, type LibraryDocument } from "../api";
import { useHits } from "./HitNavigation";

const PdfReader = lazy(() => import("./PdfReader"));
const EpubReader = lazy(() => import("./EpubReader"));

export function DocumentReader() {
  const { id = "" } = useParams();
  const { hit, bar } = useHits();
  const [doc, setDoc] = useState<LibraryDocument>();
  const [error, setError] = useState("");
  const [count, setCount] = useState(0);
  const [page, setPage] = useState(hit?.page ?? 1);
  const [zoom, setZoom] = useState(100);

  useEffect(() => {
    if (hit) setPage(hit.page ?? 1);
  }, [hit]);
  useEffect(() => {
    const controller = new AbortController();
    api.getDocument(id, controller.signal).then(setDoc).catch(err => {
      if (!controller.signal.aborted) setError(err.message);
    });
    return () => controller.abort();
  }, [id]);

  const url = api.documentDownloadUrl(id);
  const unit = doc?.kind === "pdf" ? "Страница" : "Глава";
  const Reader = doc?.kind === "pdf" ? PdfReader : EpubReader;
  return (
    <article className="reader">
      <header>
        {bar ?? <Link to="/">← К поиску</Link>}
        {doc && <>
          <strong className={hit?.inTitle ? "found" : ""}>{doc.title}</strong>
          <a className="btn" href={url} download>Скачать</a>
        </>}
      </header>
      {error && <p className="notice notice--error" role="alert">{error}</p>}
      {doc && <>
        <div className="reader-controls">
          <button className="btn" disabled={page <= 1} aria-label="Назад" onClick={() => setPage(page - 1)}>‹</button>
          <label>{unit} <input key={page} type="number" min={1} max={count} defaultValue={page}
            onKeyDown={e => { if (e.key === "Enter") e.currentTarget.blur(); }}
            onBlur={e => {
              const next = e.target.valueAsNumber;
              if (Number.isInteger(next) && next > 0 && next <= count) setPage(next);
              else e.target.value = String(page);
            }} /> из {count || "…"}</label>
          <button className="btn" disabled={page >= count} aria-label="Вперёд" onClick={() => setPage(page + 1)}>›</button>
          <button className="btn" disabled={zoom <= 60} aria-label="Уменьшить" onClick={() => setZoom(zoom - 20)}>−</button>
          {zoom}%
          <button className="btn" disabled={zoom >= 300} aria-label="Увеличить" onClick={() => setZoom(zoom + 20)}>+</button>
        </div>
        {hit && !hit.inTitle && !hit.page && <p className="unmapped">Расположение пока неизвестно: {hit.text}</p>}
        <Suspense fallback={<p>Открываю документ…</p>}>
          <Reader url={url} page={page} scale={zoom / 100} hit={hit?.page === page ? hit : undefined} onCount={setCount} />
        </Suspense>
      </>}
    </article>
  );
}
