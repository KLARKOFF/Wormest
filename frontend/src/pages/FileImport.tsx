import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "../api";

type ImportCounts = { notes: number; documents: number };
type Props = { onImported: (counts: ImportCounts) => void };

export function FileImport({ onImported }: Props) {
  const inputRef = useRef<HTMLInputElement>(null);
  const upload = useRef<AbortController | null>(null);
  const [dragging, setDragging] = useState(false);
  const [progress, setProgress] = useState("");
  const [summary, setSummary] = useState("");
  const [errors, setErrors] = useState<string[]>([]);

  const importFiles = useCallback(async (files: File[]) => {
    if (upload.current || files.length === 0) return;
    const controller = new AbortController();
    upload.current = controller;
    setSummary("");
    setErrors([]);
    const counts = { notes: 0, documents: 0 };
    const failures: string[] = [];
    try {
      for (const [index, file] of files.entries()) {
        setProgress(`Загрузка ${index + 1} из ${files.length}…`);
        try {
          const item = await api.importFile(file, controller.signal);
          if (controller.signal.aborted) return;
          if ("kind" in item) counts.documents++;
          else counts.notes++;
        } catch (err) {
          if (controller.signal.aborted) return;
          const message = err instanceof Error ? err.message : "Не удалось загрузить файл";
          failures.push(`${file.name}: ${message}`);
        }
      }
      const imported = counts.notes + counts.documents;
      setSummary(`Загружено: ${imported} из ${files.length}`);
      setErrors(failures);
      onImported(counts);
    } finally {
      upload.current = null;
      if (!controller.signal.aborted) setProgress("");
    }
  }, [onImported]);

  useEffect(() => {
    let depth = 0;
    const hasFiles = (event: DragEvent) => event.dataTransfer?.types.includes("Files");
    const enter = (event: DragEvent) => {
      if (!hasFiles(event)) return;
      depth++;
      setDragging(true);
    };
    const leave = (event: DragEvent) => {
      if (!hasFiles(event)) return;
      depth = Math.max(0, depth - 1);
      if (depth === 0) setDragging(false);
    };
    const over = (event: DragEvent) => {
      if (!event.dataTransfer || !hasFiles(event)) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = upload.current ? "none" : "copy";
    };
    const drop = (event: DragEvent) => {
      if (!event.dataTransfer || !hasFiles(event)) return;
      event.preventDefault();
      event.stopPropagation();
      depth = 0;
      setDragging(false);
      void importFiles(Array.from(event.dataTransfer.files));
    };
    window.addEventListener("dragenter", enter, true);
    window.addEventListener("dragleave", leave, true);
    window.addEventListener("dragover", over, true);
    window.addEventListener("drop", drop, true);
    return () => {
      window.removeEventListener("dragenter", enter, true);
      window.removeEventListener("dragleave", leave, true);
      window.removeEventListener("dragover", over, true);
      window.removeEventListener("drop", drop, true);
    };
  }, [importFiles]);

  useEffect(() => () => upload.current?.abort(), []);

  return (
    <div className="file-import">
      <button type="button" className="btn" disabled={!!progress} onClick={() => inputRef.current?.click()}>
        Добавить файлы
      </button>
      <input
        ref={inputRef}
        type="file"
        accept=".md,.markdown,.pdf,.epub,text/markdown,application/pdf,application/epub+zip"
        aria-label="Файлы для импорта"
        multiple
        hidden
        onChange={(event) => {
          const files = Array.from(event.currentTarget.files ?? []);
          event.currentTarget.value = "";
          void importFiles(files);
        }}
      />
      <small>Выберите или перетащите Markdown, PDF и EPUB.</small>
      <div role="status">{progress || summary}</div>
      {errors.length > 0 && (
        <ul className="file-import__errors notice notice--error" role="alert">
          {errors.map((error, index) => <li key={index}>{error}</li>)}
        </ul>
      )}
      {dragging && (
        <div className="file-import__overlay" aria-hidden="true">
          <strong>{progress ? "Дождитесь окончания загрузки" : "Отпустите файлы, чтобы добавить их"}</strong>
        </div>
      )}
    </div>
  );
}
