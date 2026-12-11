"use client";

import dynamic from "next/dynamic";

import type { DocumentMeta, EditorBlock, HeadingBlock } from "@/lib/contract";

import PhotoGridEditor from "./PhotoGridEditor";
import TableEditor from "./TableEditor";

const ParagraphEditor = dynamic(() => import("./ParagraphEditor"), {
  ssr: false,
  loading: () => (
    <div className="rounded-lg border border-line/70 bg-ink/30 px-3 py-4 text-xs text-stone-500">
      Cargando editor de texto…
    </div>
  ),
});

export type AddBlockType =
  | "heading1"
  | "heading2"
  | "heading3"
  | "paragraph"
  | "table"
  | "photo_grid"
  | "page_break";

interface BlockListProps {
  blocks: EditorBlock[];
  meta: DocumentMeta;
  selectedKey: string | null;
  onSelect: (key: string) => void;
  onChange: (key: string, block: EditorBlock) => void;
  onMove: (key: string, delta: -1 | 1) => void;
  onRemove: (key: string) => void;
  onAdd: (type: AddBlockType) => void;
}

export default function BlockList({
  blocks,
  meta,
  selectedKey,
  onSelect,
  onChange,
  onMove,
  onRemove,
  onAdd,
}: BlockListProps) {
  return (
    <section className="flex min-h-0 flex-col gap-3" aria-label="Bloques del documento">
      <div className="flex flex-wrap items-center gap-1.5 rounded-xl border border-line bg-panel/80 p-2">
        <span className="px-1 font-mono text-[10px] uppercase tracking-widest text-stone-500">Añadir</span>
        <AddButton onClick={() => onAdd("heading1")}>H1</AddButton>
        <AddButton onClick={() => onAdd("heading2")}>H2</AddButton>
        <AddButton onClick={() => onAdd("heading3")}>H3</AddButton>
        <AddButton onClick={() => onAdd("paragraph")}>Párrafo</AddButton>
        <AddButton onClick={() => onAdd("table")}>Tabla</AddButton>
        <AddButton onClick={() => onAdd("photo_grid")}>Fotos</AddButton>
        <AddButton onClick={() => onAdd("page_break")}>Salto de página</AddButton>
        <span className="ml-auto pr-1 font-mono text-[10px] text-stone-500">{blocks.length} bloques</span>
      </div>

      <ol className="flex flex-col gap-2 pb-6">
        {blocks.map((block, index) => {
          const selected = block.key === selectedKey;
          return (
            <li key={block.key}>
              <article
                onMouseDown={() => onSelect(block.key)}
                className={`rounded-xl border bg-panel/70 transition ${
                  selected ? "border-accent/60 shadow-[0_0_0_1px_rgba(249,115,22,0.25)]" : "border-line hover:border-line/80"
                }`}
              >
                <header className="flex items-center gap-2 border-b border-line/60 px-2.5 py-1.5">
                  <span className="font-mono text-[10px] uppercase tracking-widest text-accent/80">
                    {blockLabel(block)}
                  </span>
                  <span className="font-mono text-[10px] text-stone-600">#{index + 1}</span>
                  <div className="ml-auto flex items-center gap-1">
                    <IconButton
                      label="Subir bloque"
                      disabled={index === 0}
                      onClick={() => onMove(block.key, -1)}
                    >
                      ↑
                    </IconButton>
                    <IconButton
                      label="Bajar bloque"
                      disabled={index === blocks.length - 1}
                      onClick={() => onMove(block.key, 1)}
                    >
                      ↓
                    </IconButton>
                    <IconButton label="Eliminar bloque" onClick={() => onRemove(block.key)} danger>
                      ×
                    </IconButton>
                  </div>
                </header>
                <div className="px-2.5 py-2.5">
                  <BlockBody block={block} meta={meta} onChange={(next) => onChange(block.key, next)} />
                </div>
              </article>
            </li>
          );
        })}
        {blocks.length === 0 && (
          <li className="rounded-xl border border-dashed border-line bg-panel/40 px-4 py-10 text-center text-sm text-stone-500">
            El documento no tiene bloques. Añade un encabezado o un párrafo para empezar.
          </li>
        )}
      </ol>
    </section>
  );
}

function BlockBody({
  block,
  meta,
  onChange,
}: {
  block: EditorBlock;
  meta: DocumentMeta;
  onChange: (block: EditorBlock) => void;
}) {
  switch (block.type) {
    case "heading":
      return (
        <div className="flex items-center gap-2">
          <select
            value={block.level}
            onChange={(event) =>
              onChange({ ...block, level: Number(event.target.value) as HeadingBlock["level"] })
            }
            aria-label="Nivel del encabezado"
            className="rounded-md border border-line bg-panel-soft px-2 py-1.5 text-xs text-stone-200 outline-none focus:border-accent/60"
          >
            <option value={1}>Nivel 1</option>
            <option value={2}>Nivel 2</option>
            <option value={3}>Nivel 3</option>
          </select>
          <input
            value={block.text}
            onChange={(event) => onChange({ ...block, text: event.target.value })}
            placeholder="Título de la sección"
            aria-label="Texto del encabezado"
            className="w-full rounded-md border border-line bg-ink/40 px-3 py-1.5 text-sm font-semibold text-stone-100 outline-none focus:border-accent/60"
          />
        </div>
      );
    case "paragraph":
      return (
        <ParagraphEditor
          runs={block.runs}
          onChange={(runs) => onChange({ ...block, runs })}
        />
      );
    case "table":
      return <TableEditor block={block} onChange={onChange} />;
    case "photo_grid":
      return <PhotoGridEditor block={block} meta={meta} onChange={onChange} />;
    case "page_break":
      return (
        <p className="text-xs text-stone-500">
          Salto de página forzado. Si ya estás al inicio de una página no se crea una página en blanco.
        </p>
      );
  }
}

function blockLabel(block: EditorBlock): string {
  switch (block.type) {
    case "heading":
      return `Encabezado H${block.level}`;
    case "paragraph":
      return "Párrafo";
    case "table":
      return "Tabla";
    case "photo_grid":
      return "Grilla de fotos";
    case "page_break":
      return "Salto de página";
  }
}

function AddButton({ onClick, children }: { onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="rounded-md border border-line bg-panel-soft/70 px-2 py-1 text-xs text-stone-300 transition hover:border-accent/50 hover:text-accent"
    >
      {children}
    </button>
  );
}

function IconButton({
  label,
  disabled,
  danger,
  onClick,
  children,
}: {
  label: string;
  disabled?: boolean;
  danger?: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      disabled={disabled}
      onClick={onClick}
      className={`grid h-6 w-6 place-items-center rounded-md border border-transparent text-xs transition disabled:opacity-30 ${
        danger
          ? "text-stone-500 hover:border-red-500/30 hover:bg-red-500/10 hover:text-red-400"
          : "text-stone-400 hover:border-line hover:bg-panel-soft hover:text-stone-100"
      }`}
    >
      {children}
    </button>
  );
}
