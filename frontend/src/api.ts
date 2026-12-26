// Тонкая обёртка над fetch и типы ответов бэкенда.

export type User = {
  id: string;
  email: string;
  displayName: string;
  createdAt: string;
};

export type Note = {
  id: string;
  ownerId: string;
  title: string;
  body: string;
  documentId: string | null;
  quoteLocation: string | null;
  tags: string[];
  version: number;
  createdAt: string;
  updatedAt: string;
};

export type NoteSummary = Pick<Note, "id" | "title" | "tags" | "updatedAt"> & {
  snippet: string;
};

export type NoteInput = {
  title: string;
  body: string;
  tags: string[];
  documentId?: string | null;
  quoteLocation?: string | null;
};

export type TagCount = { name: string; count: number };

export type Mode = "literal" | "fulltext" | "semantic";
export type SearchHit = {
  modes: Mode[];
  inTitle?: boolean;
  page?: number;
  offset: number;
  before?: string;
  text: string;
  after?: string;
};
export type SearchResult = {
  id: string;
  title: string;
  kind: "note" | "pdf" | "epub";
  hits: SearchHit[];
  truncated?: boolean;
};
export type SearchResponse = {
  items: SearchResult[];
  semanticUnavailable?: boolean;
  indexing?: boolean;
  truncated?: boolean;
};

export type LibraryDocument = {
  id: string;
  title: string;
  kind: "pdf" | "epub";
  fileSize: number;
  createdAt: string;
  status: "uploaded" | "processing" | "ready" | "failed";
  match?: "literal" | "fulltext" | "semantic";
  snippet?: string;
};

export class ApiError extends Error {
  status: number;
  data: unknown;

  constructor(status: number, message: string, data: unknown) {
    super(message);
    this.status = status;
    this.data = data;
  }
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const isFile = body instanceof Blob;
  const res = await fetch(`/api${path}`, {
    method,
    signal,
    credentials: "same-origin",
    headers: body === undefined ? undefined : {
      "Content-Type": isFile ? "application/octet-stream" : "application/json",
    },
    body: isFile ? body : JSON.stringify(body),
  });

  if (res.status === 204) return undefined as T;

  const data = await res.json().catch(() => null);
  if (!res.ok) {
    const message =
      data && typeof data === "object" && "error" in data
        ? String((data as { error: unknown }).error)
        : `Сервер ответил ${res.status}`;
    throw new ApiError(res.status, message, data);
  }
  return data as T;
}

export const api = {
  search: (params: URLSearchParams, signal: AbortSignal) =>
    request<SearchResponse>("GET", `/search?${params}`, undefined, signal),
  me: () => request<User>("GET", "/auth/me"),
  login: (email: string, password: string) =>
    request<User>("POST", "/auth/login", { email, password }),
  register: (email: string, password: string, displayName: string) =>
    request<User>("POST", "/auth/register", { email, password, displayName }),
  logout: () => request<void>("POST", "/auth/logout"),

  listNotes: (tag: string, query: string) => {
    const params = new URLSearchParams();
    if (tag) params.set("tag", tag);
    if (query) params.set("q", query);
    return request<NoteSummary[]>("GET", params.size ? `/notes?${params}` : "/notes");
  },
  getNote: (id: string) => request<Note>("GET", `/notes/${id}`),
  createNote: (input: NoteInput) => request<Note>("POST", "/notes", input),
  updateNote: (id: string, input: NoteInput, version: number) =>
    request<Note>("PUT", `/notes/${id}`, { ...input, version }),
  deleteNote: (id: string) => request<void>("DELETE", `/notes/${id}`),

  importFile: (file: File, signal: AbortSignal) =>
    request<Note | LibraryDocument>("POST", `/import?${new URLSearchParams({ name: file.name })}`, file, signal),
  listDocuments: (query: string, signal: AbortSignal) =>
    request<LibraryDocument[]>("GET", query ? `/documents?${new URLSearchParams({ q: query })}` : "/documents",
      undefined, signal),
  getDocument: (id: string, signal: AbortSignal) =>
    request<LibraryDocument>("GET", `/documents/${encodeURIComponent(id)}`, undefined, signal),
  documentDownloadUrl: (id: string) => `/api/documents/${encodeURIComponent(id)}/file`,

  listTags: () => request<TagCount[]>("GET", "/tags"),
};

/** При 409 бэкенд кладёт в ответ актуальную версию заметки. */
export function conflictNote(err: unknown): Note | null {
  if (err instanceof ApiError && err.status === 409) {
    const data = err.data as { note?: Note } | null;
    return data?.note ?? null;
  }
  return null;
}
