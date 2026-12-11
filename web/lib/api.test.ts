import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError, assetUrl, createReport, fetchPreview, previewUrl, updateReport } from "./api";
import { emptyDocument } from "./contract";
import { toContract } from "./serialize";

function jsonResponse(body: unknown, status = 200, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("cliente de API", () => {
  it("crea un informe y devuelve el id", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ id: "abc" }, 201));
    vi.stubGlobal("fetch", fetchMock);

    const id = await createReport(toContract(emptyDocument()));
    expect(id).toBe("abc");
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toMatch(/\/api\/v1\/reports$/);
    expect(init.method).toBe("POST");
    const body = JSON.parse(String(init.body)) as Record<string, unknown>;
    expect(body).toHaveProperty("meta");
    expect(body).toHaveProperty("blocks");
    expect(JSON.stringify(body)).not.toContain('"key"');
  });

  it("actualiza un informe existente", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ id: "abc" }));
    vi.stubGlobal("fetch", fetchMock);
    await updateReport("abc", toContract(emptyDocument()));
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toMatch(/\/api\/v1\/reports\/abc$/);
    expect(init.method).toBe("PUT");
  });

  it("convierte errores de validación en ApiError con issues", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        jsonResponse(
          { error: "documento inválido", issues: [{ path: "meta.title", message: "es obligatorio" }] },
          400,
        ),
      ),
    );
    await expect(createReport(toContract(emptyDocument()))).rejects.toMatchObject({
      name: "ApiError",
      status: 400,
      issues: [{ path: "meta.title", message: "es obligatorio" }],
    });
  });

  it("incluye el detalle del fallo de compilación", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "no se pudo compilar", detail: "typst: error" }, 422)),
    );
    const error = await createReport(toContract(emptyDocument())).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect(String((error as Error).message)).toContain("typst: error");
  });

  it("construye URLs de vista previa, DOCX y activos", () => {
    expect(previewUrl("abc", 3)).toMatch(/\/api\/v1\/reports\/abc\/preview\.pdf\?rev=3$/);
    expect(assetUrl("6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02")).toMatch(
      /\/api\/v1\/assets\/6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02$/,
    );
  });

  it("lee el número de páginas de la cabecera", async () => {
    const blob = new Blob(["%PDF-1.7"], { type: "application/pdf" });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(blob, { status: 200, headers: { "X-FolioPress-Pages": "3" } })));
    const result = await fetchPreview("abc", 1);
    expect(result.pages).toBe(3);
    expect(result.blob.type).toBe("application/pdf");
  });

  it("propaga el error de compilación de la vista previa", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(jsonResponse({ error: "fallo", detail: "detalle" }, 422)));
    await expect(fetchPreview("abc", 1)).rejects.toBeInstanceOf(ApiError);
  });
});
