/* eslint-disable @next/next/no-img-element */
"use client";

import { useRef, useState } from "react";

import { assetUrl, uploadAsset } from "@/lib/api";
import {
  MAX_CAPTION,
  MAX_GRID_ITEMS,
  newKey,
  photoCellWidthMm,
  type DocumentMeta,
  type PhotoGridBlock,
} from "@/lib/contract";

interface PhotoGridEditorProps {
  block: PhotoGridBlock;
  meta: DocumentMeta;
  onChange: (block: PhotoGridBlock) => void;
}

export default function PhotoGridEditor({ block, meta, onChange }: PhotoGridEditorProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleFiles = async (files: FileList | null) => {
    if (!files || files.length === 0) return;
    setError(null);
    setUploading(true);
    const items = [...block.items];
    try {
      for (const file of Array.from(files)) {
        if (items.length >= MAX_GRID_ITEMS) break;
        const asset = await uploadAsset(file);
        items.push({
          key: newKey("i"),
          assetId: asset.id,
          caption: file.name.replace(/\.[^.]+$/, ""),
        });
      }
      onChange({ ...block, items });
    } catch (err) {
      setError(err instanceof Error ? err.message : "No se pudo subir la imagen.");
    } finally {
      setUploading(false);
      if (inputRef.current) inputRef.current.value = "";
    }
  };

  const updateCaption = (index: number, caption: string) => {
    onChange({
      ...block,
      items: block.items.map((item, i) => (i === index ? { ...item, caption } : item)),
    });
  };

  const removeItem = (index: number) => {
    onChange({ ...block, items: block.items.filter((_, i) => i !== index) });
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <label className="text-xs text-stone-400" htmlFor={`columns-${block.key}`}>
          Columnas
        </label>
        <select
          id={`columns-${block.key}`}
          value={block.columns}
          onChange={(event) => onChange({ ...block, columns: Number(event.target.value) === 3 ? 3 : 2 })}
          className="rounded-md border border-line bg-panel-soft px-2 py-1 text-xs text-stone-200 outline-none focus:border-accent/60"
        >
          <option value={2}>2</option>
          <option value={3}>3</option>
        </select>
        <span className="font-mono text-[10px] text-stone-500">
          ancho por foto: {photoCellWidthMm(meta, block.columns).toFixed(1)} mm
        </span>
        <button
          type="button"
          onClick={() => inputRef.current?.click()}
          disabled={uploading || block.items.length >= MAX_GRID_ITEMS}
          className="ml-auto rounded-md border border-accent/50 bg-accent/10 px-2.5 py-1 text-xs font-medium text-accent transition hover:bg-accent/20 disabled:opacity-40"
        >
          {uploading ? "Subiendo…" : "+ Añadir fotos"}
        </button>
        <input
          ref={inputRef}
          type="file"
          accept="image/png,image/jpeg"
          multiple
          className="hidden"
          onChange={(event) => void handleFiles(event.target.files)}
        />
      </div>

      {error && (
        <p className="rounded-md border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-red-300">{error}</p>
      )}

      {block.items.length === 0 ? (
        <div className="rounded-lg border border-dashed border-line bg-ink/30 px-4 py-6 text-center text-xs text-stone-500">
          Sin fotos. Añade imágenes PNG o JPEG (máximo 8 MiB cada una).
        </div>
      ) : (
        <ul className="grid grid-cols-2 gap-2">
          {block.items.map((item, index) => (
            <li key={item.key} className="overflow-hidden rounded-lg border border-line/80 bg-ink/40">
              <div className="relative">
                <img
                  src={assetUrl(item.assetId)}
                  alt={item.caption || `Foto ${index + 1}`}
                  className="h-24 w-full object-cover"
                />
                <button
                  type="button"
                  onClick={() => removeItem(index)}
                  title="Quitar foto"
                  className="absolute right-1 top-1 grid h-6 w-6 place-items-center rounded-md bg-ink/80 text-stone-300 transition hover:bg-red-500/80 hover:text-white"
                >
                  ×
                </button>
              </div>
              <input
                value={item.caption}
                maxLength={MAX_CAPTION}
                placeholder="Pie de foto"
                onChange={(event) => updateCaption(index, event.target.value)}
                aria-label={`Pie de foto ${index + 1}`}
                className="w-full border-t border-line/80 bg-transparent px-2 py-1.5 text-xs text-stone-300 placeholder:text-stone-600 outline-none focus:bg-panel-soft/60"
              />
            </li>
          ))}
        </ul>
      )}
      <p className="text-right font-mono text-[10px] text-stone-500">
        {block.items.length} / {MAX_GRID_ITEMS} fotos
      </p>
    </div>
  );
}
