"use client";

import { useCallback, useEffect, useRef, useState } from "react";

import { ApiError, createReport, fetchPreview, updateReport } from "@/lib/api";
import {
  createHeading,
  createParagraph,
  emptyDocument,
  newKey,
  validateDocument,
  type EditorBlock,
  type EditorDocument,
  type DocumentMeta,
} from "@/lib/contract";
import { createDebouncer, type Debouncer } from "@/lib/debounce";
import { toContract } from "@/lib/serialize";

import BlockList, { type AddBlockType } from "./BlockList";
import PageSidebar from "./PageSidebar";
import PreviewPane from "./PreviewPane";
import type { EditorStatus } from "./status";

export default function EditorShell() {
  const [doc, setDoc] = useState<EditorDocument>(emptyDocument);
  const [selectedKey, setSelectedKey] = useState<string | null>(doc.blocks[0]?.key ?? null);
  const [status, setStatus] = useState<EditorStatus>({ kind: "idle" });
  const [preview, setPreview] = useState<{ url: string; pages: number | null } | null>(null);
  const [reportId, setReportId] = useState<string | null>(null);

  const reportIdRef = useRef<string | null>(null);
  const sequenceRef = useRef(0);
  const objectUrlRef = useRef<string | null>(null);
  const debouncerRef = useRef<Debouncer<[EditorDocument]> | null>(null);

  const saveAndCompile = useCallback(async (current: EditorDocument) => {
    const issues = validateDocument(current);
    if (issues.length > 0) {
      setStatus({ kind: "invalid", issues });
      return;
    }

    const sequence = ++sequenceRef.current;
    setStatus({ kind: "saving" });

    try {
      const contract = toContract(current);
      let id = reportIdRef.current;
      if (!id) {
        id = await createReport(contract);
        reportIdRef.current = id;
        if (sequence === sequenceRef.current) setReportId(id);
      } else {
        await updateReport(id, contract);
      }

      const result = await fetchPreview(id, sequence);
      if (sequence !== sequenceRef.current) return;

      const url = URL.createObjectURL(result.blob);
      if (objectUrlRef.current) URL.revokeObjectURL(objectUrlRef.current);
      objectUrlRef.current = url;
      setPreview({ url, pages: result.pages });
      setStatus({ kind: "ready", pages: result.pages });
    } catch (error) {
      if (sequence !== sequenceRef.current) return;
      if (error instanceof ApiError) {
        if (error.status === 404) {
          // El servidor se reinició o perdió el informe: la próxima edición
          // creará uno nuevo.
          reportIdRef.current = null;
          setReportId(null);
        }
        setStatus({ kind: "error", message: error.message, issues: error.issues });
      } else {
        setStatus({
          kind: "error",
          message:
            error instanceof Error
              ? `${error.message} (¿está arrancado el servidor en ${apiHint()}?)`
              : "Error inesperado al compilar.",
          issues: [],
        });
      }
    }
  }, []);

  if (debouncerRef.current === null) {
    debouncerRef.current = createDebouncer((next: EditorDocument) => {
      void saveAndCompile(next);
    }, 750);
  }

  // Guarda y recompila tras cada cambio (con debounce), incluida la carga inicial.
  useEffect(() => {
    debouncerRef.current?.(doc);
  }, [doc]);

  useEffect(() => {
    return () => {
      debouncerRef.current?.cancel();
      if (objectUrlRef.current) {
        URL.revokeObjectURL(objectUrlRef.current);
        objectUrlRef.current = null;
      }
    };
  }, []);

  const updateMeta = (patch: Partial<DocumentMeta>) => {
    setDoc((current) => ({ ...current, meta: { ...current.meta, ...patch } }));
  };

  const updateBlock = (key: string, block: EditorBlock) => {
    setDoc((current) => ({
      ...current,
      blocks: current.blocks.map((item) => (item.key === key ? block : item)),
    }));
  };

  const moveBlock = (key: string, delta: -1 | 1) => {
    setDoc((current) => {
      const index = current.blocks.findIndex((block) => block.key === key);
      const target = index + delta;
      if (index < 0 || target < 0 || target >= current.blocks.length) return current;
      const blocks = [...current.blocks];
      [blocks[index], blocks[target]] = [blocks[target], blocks[index]];
      return { ...current, blocks };
    });
  };

  const removeBlock = (key: string) => {
    const index = doc.blocks.findIndex((block) => block.key === key);
    if (index < 0) return;
    const remaining = doc.blocks.filter((block) => block.key !== key);
    const nextSelection = remaining[Math.min(index, remaining.length - 1)]?.key ?? null;
    setDoc((current) => ({ ...current, blocks: current.blocks.filter((block) => block.key !== key) }));
    setSelectedKey((selected) => (selected === key ? nextSelection : selected));
  };

  const addBlock = (type: AddBlockType) => {
    const block = makeBlock(type);
    setDoc((current) => {
      const index = current.blocks.findIndex((item) => item.key === selectedKey);
      const at = index >= 0 ? index + 1 : current.blocks.length;
      const blocks = [...current.blocks];
      blocks.splice(at, 0, block);
      return { ...current, blocks };
    });
    setSelectedKey(block.key);
  };

  const compileNow = () => {
    debouncerRef.current?.cancel();
    void saveAndCompile(doc);
  };

  return (
    <div className="min-h-screen">
      <header className="sticky top-0 z-20 border-b border-line/80 bg-ink/85 backdrop-blur">
        <div className="mx-auto flex max-w-[1750px] flex-wrap items-center gap-3 px-4 py-2.5">
          <div className="flex items-center gap-2.5">
            <span className="grid h-9 w-9 place-items-center rounded-lg border border-accent/50 bg-accent/15 font-mono text-sm font-bold text-accent">
              FP
            </span>
            <div className="leading-tight">
              <h1 className="text-sm font-semibold tracking-tight text-stone-100">FolioPress</h1>
              <p className="font-mono text-[10px] uppercase tracking-widest text-stone-500">JSON → Typst → PDF</p>
            </div>
          </div>
          <StatusPill status={status} />
          {reportId && (
            <code className="hidden rounded border border-line bg-panel-soft/60 px-1.5 py-0.5 font-mono text-[10px] text-stone-500 sm:block">
              {reportId.slice(0, 8)}
            </code>
          )}
          <div className="ml-auto flex items-center gap-2">
            <span className="hidden text-[11px] text-stone-500 md:block">
              Medidas en mm · compilación determinista
            </span>
            <button
              type="button"
              onClick={compileNow}
              disabled={status.kind === "saving"}
              className="rounded-lg border border-accent/60 bg-accent/15 px-3 py-1.5 text-xs font-semibold text-accent transition hover:bg-accent/25 disabled:opacity-40"
            >
              Guardar y compilar
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto grid max-w-[1750px] gap-3 px-3 py-3 lg:grid-cols-[290px_minmax(0,1fr)] xl:grid-cols-[290px_minmax(0,1fr)_minmax(380px,540px)]">
        <div className="order-2 lg:order-1">
          <PageSidebar meta={doc.meta} onChange={updateMeta} />
        </div>
        <div className="order-1 min-w-0 lg:order-2">
          <BlockList
            blocks={doc.blocks}
            meta={doc.meta}
            selectedKey={selectedKey}
            onSelect={setSelectedKey}
            onChange={updateBlock}
            onMove={moveBlock}
            onRemove={removeBlock}
            onAdd={addBlock}
          />
        </div>
        <div className="order-3 xl:sticky xl:top-[4.2rem] xl:h-[calc(100vh-5.4rem)]">
          <PreviewPane status={status} preview={preview} reportId={reportId} onCompile={compileNow} />
        </div>
      </main>
    </div>
  );
}

function StatusPill({ status }: { status: EditorStatus }) {
  const config: Record<EditorStatus["kind"], { label: string; className: string }> = {
    idle: { label: "Sin compilar", className: "border-line bg-panel-soft text-stone-400" },
    saving: { label: "Compilando", className: "border-amber-500/40 bg-amber-500/10 text-amber-300" },
    ready: { label: "PDF listo", className: "border-emerald-500/40 bg-emerald-500/10 text-emerald-300" },
    invalid: { label: "Revisar documento", className: "border-amber-500/40 bg-amber-500/10 text-amber-300" },
    error: { label: "Error", className: "border-red-500/40 bg-red-500/10 text-red-300" },
  };
  const { label, className } = config[status.kind];
  return (
    <span
      aria-live="polite"
      className={`rounded-full border px-2.5 py-0.5 font-mono text-[10px] uppercase tracking-wider ${className}`}
    >
      {label}
    </span>
  );
}

function makeBlock(type: AddBlockType): EditorBlock {
  switch (type) {
    case "heading1":
      return createHeading(1, "Nueva sección");
    case "heading2":
      return createHeading(2, "Nuevo apartado");
    case "heading3":
      return createHeading(3, "Nuevo detalle");
    case "paragraph":
      return createParagraph("");
    case "table":
      return {
        key: newKey("t"),
        type: "table",
        headers: ["Columna 1", "Columna 2"],
        rows: [
          ["", ""],
          ["", ""],
        ],
      };
    case "photo_grid":
      return { key: newKey("g"), type: "photo_grid", columns: 2, items: [] };
    case "page_break":
      return { key: newKey("pb"), type: "page_break" };
  }
}

function apiHint(): string {
  return process.env.NEXT_PUBLIC_API_BASE ?? "http://localhost:8081";
}
