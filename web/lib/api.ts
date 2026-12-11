import type { ContractDocument } from "./contract";

/** Base de la API; se puede sobreescribir con NEXT_PUBLIC_API_BASE. */
export const API_BASE = (process.env.NEXT_PUBLIC_API_BASE ?? "http://localhost:8081").replace(/\/+$/, "");

export interface ValidationIssuePayload {
  path: string;
  message: string;
}

export class ApiError extends Error {
  readonly status: number;
  readonly issues: ValidationIssuePayload[];

  constructor(message: string, status: number, issues: ValidationIssuePayload[] = []) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.issues = issues;
  }
}

interface ErrorBody {
  error?: unknown;
  detail?: unknown;
  issues?: unknown;
}

async function toApiError(response: Response): Promise<ApiError> {
  let body: ErrorBody = {};
  try {
    body = (await response.json()) as ErrorBody;
  } catch {
    // Respuesta sin JSON (p. ej. un proxy caído).
  }
  const base = typeof body.error === "string" ? body.error : `Error ${response.status}`;
  const detail = typeof body.detail === "string" ? body.detail : "";
  const issues = Array.isArray(body.issues)
    ? (body.issues as ValidationIssuePayload[]).filter(
        (issue): issue is ValidationIssuePayload =>
          typeof issue === "object" && issue !== null && typeof issue.path === "string" && typeof issue.message === "string",
      )
    : [];
  return new ApiError(detail ? `${base}: ${detail}` : base, response.status, issues);
}

async function requestJSON<T>(path: string, init: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, init);
  if (!response.ok) throw await toApiError(response);
  return (await response.json()) as T;
}

export async function createReport(doc: ContractDocument): Promise<string> {
  const data = await requestJSON<{ id: string }>("/api/v1/reports", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(doc),
  });
  return data.id;
}

export async function updateReport(id: string, doc: ContractDocument): Promise<void> {
  await requestJSON<{ id: string }>(`/api/v1/reports/${encodeURIComponent(id)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(doc),
  });
}

export interface UploadedAsset {
  id: string;
  ext: string;
  name: string;
  sizeBytes: number;
  url: string;
}

export async function uploadAsset(file: File): Promise<UploadedAsset> {
  const form = new FormData();
  form.append("file", file);
  return requestJSON<UploadedAsset>("/api/v1/assets", { method: "POST", body: form });
}

export function previewUrl(id: string, revision: number): string {
  return `${API_BASE}/api/v1/reports/${encodeURIComponent(id)}/preview.pdf?rev=${revision}`;
}

export function docxUrl(id: string): string {
  return `${API_BASE}/api/v1/reports/${encodeURIComponent(id)}/export.docx`;
}

export function assetUrl(id: string): string {
  return `${API_BASE}/api/v1/assets/${encodeURIComponent(id)}`;
}

export interface PreviewResult {
  blob: Blob;
  pages: number | null;
}

export async function fetchPreview(id: string, revision: number): Promise<PreviewResult> {
  const response = await fetch(previewUrl(id, revision), { cache: "no-store" });
  if (!response.ok) throw await toApiError(response);
  const pagesHeader = response.headers.get("X-FolioPress-Pages");
  const pages = pagesHeader ? Number.parseInt(pagesHeader, 10) : Number.NaN;
  return {
    blob: await response.blob(),
    pages: Number.isFinite(pages) ? pages : null,
  };
}
