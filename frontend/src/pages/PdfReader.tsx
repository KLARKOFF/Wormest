import { useEffect, useRef, useState } from "react";
import { getDocument, GlobalWorkerOptions, TextLayer, type PDFDocumentProxy, type RenderTask } from "pdfjs-dist";
import worker from "pdfjs-dist/build/pdf.worker.min.mjs?url";
import "pdfjs-dist/web/pdf_viewer.css";
import { highlight, type ReaderProps } from "./reader";

GlobalWorkerOptions.workerSrc = worker;

export default function PdfReader({ url, page, scale, hit, onCount }: ReaderProps) {
  const [book, setBook] = useState<PDFDocumentProxy>();
  const [error, setError] = useState("");
  const [missing, setMissing] = useState(false);
  const host = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);

  useEffect(() => {
    const observer = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width));
    observer.observe(host.current!);
    const task = getDocument({ url, maxImageSize: 32_000_000 });
    let active = true;
    task.promise.then(pdf => {
      if (!active) return;
      onCount(pdf.numPages);
      setBook(pdf);
    }).catch(() => { if (active) setError("Не удалось открыть PDF. Проверьте, не защищён ли файл паролем."); });
    return () => {
      active = false;
      observer.disconnect();
      void task.destroy();
    };
  }, [url, onCount]);

  useEffect(() => {
    const root = host.current;
    if (!book || !root || !width) return;
    let active = true;
    let task: RenderTask | undefined;
    let layer: TextLayer | undefined;
    setError("");
    setMissing(false);
    root.replaceChildren();
    root.scrollTo(0, 0);
    book.getPage(page).then(async pdfPage => {
      if (!active) return;
      const base = pdfPage.getViewport({ scale: 1 });
      const viewport = pdfPage.getViewport({ scale: Math.min(width, 1050) / base.width * scale });
      const ratio = Math.min(window.devicePixelRatio, 2, Math.sqrt(16_000_000 / (viewport.width * viewport.height)));
      const sheet = document.createElement("div");
      sheet.className = "pdf-sheet";
      sheet.style.width = `${viewport.width}px`;
      sheet.style.setProperty("--total-scale-factor", String(viewport.scale * pdfPage.userUnit));
      const canvas = document.createElement("canvas");
      canvas.width = Math.ceil(viewport.width * ratio);
      canvas.height = Math.ceil(viewport.height * ratio);
      const text = document.createElement("div");
      text.className = "textLayer";
      sheet.append(canvas, text);
      root.append(sheet);
      task = pdfPage.render({ canvas, viewport, transform: [ratio, 0, 0, ratio, 0, 0] });
      await task.promise;
      if (!active) return;
      layer = new TextLayer({ container: text, viewport, textContentSource: pdfPage.streamTextContent() });
      await layer.render();
      if (active && hit) setMissing(!highlight(text, hit));
    }).catch(() => { if (active) setError("Не удалось отобразить страницу PDF."); });
    return () => {
      active = false;
      task?.cancel();
      layer?.cancel();
    };
  }, [book, page, width, scale, hit]);

  return <>
    {error && <p className="notice notice--error" role="alert">{error}</p>}
    {missing && hit && <p className="unmapped">Фрагмент на этой странице: {hit.text}</p>}
    <div className="pdf-pages" ref={host} />
  </>;
}
