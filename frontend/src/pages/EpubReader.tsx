import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router";
import { BlobReader, BlobWriter, TextWriter, ZipReader, type FileEntry } from "@zip.js/zip.js";
import DOMPurify from "dompurify";
import { highlight, type ReaderProps } from "./reader";

type Book = { files: Map<string, FileEntry>; chapters: string[] };

// Ссылки разрешаются только внутри архива.
function resolve(path: string, href: string) {
  const url = new URL(href, new URL(path, "https://book.invalid/"));
  if (url.origin !== "https://book.invalid") return "";
  return decodeURIComponent(url.pathname.slice(1));
}

async function read(files: Book["files"], path: string, signal: AbortSignal) {
  const file = files.get(path);
  if (!file || file.uncompressedSize > 16 * 1024 ** 2) throw Error("Глава недоступна или слишком велика.");
  return file.getData(new TextWriter(), { signal });
}

async function openBook(reader: ZipReader<Blob>, signal: AbortSignal): Promise<Book> {
  const files = new Map<string, FileEntry>();
  for (const entry of await reader.getEntries()) {
    if (!entry.directory) files.set(entry.filename, entry);
  }
  const xml = async (path: string) => new DOMParser().parseFromString(await read(files, path, signal), "application/xml");
  const container = await xml("META-INF/container.xml");
  const path = container.querySelector("rootfile")?.getAttribute("full-path");
  if (!path) throw Error("Не найдено описание EPUB.");
  const pkg = await xml(path);
  const manifest = new Map(Array.from(pkg.querySelectorAll("manifest > item"),
    item => [item.id, resolve(path, item.getAttribute("href") ?? "")]));
  const chapters = Array.from(pkg.querySelectorAll("spine > itemref"),
    ref => manifest.get(ref.getAttribute("idref") ?? "") ?? "");
  if (!chapters.length) throw Error("В книге нет глав.");
  return { files, chapters };
}

async function renderChapter(book: Book, page: number, doc: Document, urls: string[], signal: AbortSignal) {
  const path = book.chapters[page - 1];
  const source = await read(book.files, path, signal);
  const parsed = new DOMParser().parseFromString(source, "application/xhtml+xml");
  const styles: string[] = [];
  for (const element of parsed.querySelectorAll("style,link[rel=stylesheet]")) {
    if (element.localName === "style") styles.push(element.textContent ?? "");
    else {
      const css = resolve(path, element.getAttribute("href") ?? "");
      if (book.files.has(css)) styles.push(await read(book.files, css, signal));
    }
  }
  const fragment = DOMPurify.sanitize(source, {
    RETURN_DOM_FRAGMENT: true, USE_PROFILES: { html: true, svg: true },
    FORBID_TAGS: ["style", "link", "form", "input", "button", "audio", "video", "source", "meta", "base", "use"],
    FORBID_ATTR: ["srcset", "ping", "target", "autofocus", "action", "formaction"],
  });
  if (!fragment) throw Error("Не удалось прочитать разметку главы.");
  let budget = 64 * 1024 ** 2;
  for (const image of fragment.querySelectorAll("img,image")) {
    const ref = image.getAttribute("src") || image.getAttribute("href") || image.getAttribute("xlink:href");
    const file = ref && book.files.get(resolve(path, ref));
    if (!file || file.uncompressedSize > budget) continue;
    budget -= file.uncompressedSize;
    const blob = await file.getData(new BlobWriter(), { signal });
    signal.throwIfAborted();
    const url = URL.createObjectURL(blob);
    urls.push(url);
    image.setAttribute(image.localName === "img" ? "src" : "href", url);
  }
  for (const link of fragment.querySelectorAll("[href], [xlink\\:href]")) {
    if (link.localName !== "image") link.removeAttribute("href");
    link.removeAttribute("xlink:href");
  }
  signal.throwIfAborted();
  const style = doc.createElement("style");
  style.textContent = styles.join("\n") + `
    body { max-width: 42em; margin: auto; padding: 1.5em; line-height: 1.6; overflow-wrap: anywhere; }
    img,svg { max-width:100%; height:auto; }
    mark { background:#ffdf65!important; color:#152237!important; }
    mark.meaning { background:#a7d6ff!important; }
    @media(prefers-color-scheme:dark) { body { background:#1b212c; color:#e3e6ec; } }
  `;
  doc.head.append(style);
  doc.body.replaceChildren(fragment);
}

export default function EpubReader({ url, page, scale, hit, onCount }: ReaderProps) {
  const navigate = useNavigate();
  const [book, setBook] = useState<Book>();
  const [error, setError] = useState("");
  const [missing, setMissing] = useState(false);
  const frame = useRef<HTMLIFrameElement>(null);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    let reader: ZipReader<Blob> | undefined;
    async function load() {
      const response = await fetch(url, { signal });
      if (!response.ok) throw Error("Не удалось загрузить книгу.");
      const data = await response.blob();
      signal.throwIfAborted();
      reader = new ZipReader(new BlobReader(data), { useWebWorkers: false });
      const next = await openBook(reader, signal);
      if (!signal.aborted) {
        onCount(next.chapters.length);
        setBook(next);
      }
    }
    load().catch(() => { if (!signal.aborted) setError("Не удалось открыть EPUB."); });
    return () => { controller.abort(); void reader?.close(); };
  }, [url, onCount]);

  useEffect(() => {
    const iframe = frame.current;
    if (!book || !iframe) return;
    const controller = new AbortController();
    const { signal } = controller;
    const urls: string[] = [];
    setError("");
    setMissing(false);
    iframe.onload = async () => {
      const doc = iframe.contentDocument;
      if (!doc || signal.aborted) return;
      // Нажатия клавиш внутри iframe не всплывают в окно приложения.
      doc.addEventListener("keydown", event => {
        if ((event.ctrlKey || event.metaKey) && event.code === "KeyK") {
          event.preventDefault();
          navigate("/", { state: { focusSearch: true } });
        }
      }, { signal });
      try {
        await renderChapter(book, page, doc, urls, signal);
        doc.documentElement.style.fontSize = `${scale * 112.5}%`;
        if (hit) setMissing(!highlight(doc.body, hit));
      } catch {
        if (!signal.aborted) setError("Не удалось открыть главу EPUB.");
      }
    };
    iframe.srcdoc = `<!doctype html><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src blob: data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'"><body></body>`;
    return () => {
      controller.abort();
      iframe.onload = null;
      urls.forEach(url => URL.revokeObjectURL(url));
    };
  }, [book, page, scale, hit, navigate]);

  return <>
    {error && <p className="notice notice--error" role="alert">{error}</p>}
    {missing && hit && <p className="unmapped">Фрагмент в этой главе: {hit.text}</p>}
    <iframe ref={frame} sandbox="allow-same-origin" title={`Глава ${page}`} className="epub-page" />
  </>;
}
