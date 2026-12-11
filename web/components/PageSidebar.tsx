"use client";

import {
  MAX_HEADING,
  MAX_MARGIN_MM,
  PAGE_SIZES_MM,
  contentHeightMm,
  contentWidthMm,
  photoCellWidthMm,
  type DocumentMeta,
  type MarginsMm,
  type PageSize,
} from "@/lib/contract";

interface PageSidebarProps {
  meta: DocumentMeta;
  onChange: (patch: Partial<DocumentMeta>) => void;
}

const marginFields: Array<{ key: keyof MarginsMm; label: string }> = [
  { key: "top", label: "Superior" },
  { key: "right", label: "Derecho" },
  { key: "bottom", label: "Inferior" },
  { key: "left", label: "Izquierdo" },
];

export default function PageSidebar({ meta, onChange }: PageSidebarProps) {
  const size = PAGE_SIZES_MM[meta.pageSize];
  const setMargin = (key: keyof MarginsMm, value: number) => {
    onChange({ marginsMm: { ...meta.marginsMm, [key]: value } });
  };

  return (
    <aside className="flex flex-col gap-3" aria-label="Propiedades de la página">
      <section className="rounded-xl border border-line bg-panel/80 p-3">
        <SectionTitle>Documento</SectionTitle>
        <div className="mt-2 space-y-2.5">
          <TextField
            label="Título"
            value={meta.title}
            maxLength={MAX_HEADING}
            onChange={(title) => onChange({ title })}
          />
          <TextField
            label="Subtítulo"
            value={meta.subtitle}
            maxLength={MAX_HEADING}
            onChange={(subtitle) => onChange({ subtitle })}
          />
          <TextField label="Autor" value={meta.author} maxLength={MAX_HEADING} onChange={(author) => onChange({ author })} />
          <TextField
            label="Organización"
            value={meta.orgName}
            maxLength={MAX_HEADING}
            onChange={(orgName) => onChange({ orgName })}
          />
          <label className="block">
            <span className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-stone-500">Fecha</span>
            <input
              type="date"
              value={meta.date}
              onChange={(event) => onChange({ date: event.target.value })}
              className="w-full rounded-md border border-line bg-ink/50 px-2.5 py-1.5 text-sm text-stone-200 outline-none focus:border-accent/60"
            />
          </label>
        </div>
      </section>

      <section className="rounded-xl border border-line bg-panel/80 p-3">
        <SectionTitle>Página</SectionTitle>
        <div className="mt-2 space-y-2.5">
          <label className="block">
            <span className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-stone-500">Tamaño</span>
            <select
              value={meta.pageSize}
              onChange={(event) => onChange({ pageSize: event.target.value as PageSize })}
              className="w-full rounded-md border border-line bg-ink/50 px-2.5 py-1.5 text-sm text-stone-200 outline-none focus:border-accent/60"
            >
              <option value="a4">A4 · 210 × 297 mm</option>
              <option value="letter">Carta · 215,9 × 279,4 mm</option>
            </select>
          </label>

          <div>
            <span className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-stone-500">
              Márgenes (mm)
            </span>
            <div className="grid grid-cols-2 gap-2">
              {marginFields.map(({ key, label }) => (
                <label key={key} className="block">
                  <span className="mb-0.5 block text-[10px] text-stone-500">{label}</span>
                  <input
                    type="number"
                    min={0}
                    max={MAX_MARGIN_MM}
                    step={1}
                    value={meta.marginsMm[key]}
                    onChange={(event) => {
                      const value = event.target.valueAsNumber;
                      setMargin(key, Number.isFinite(value) ? value : 0);
                    }}
                    className="w-full rounded-md border border-line bg-ink/50 px-2 py-1 font-mono text-sm text-stone-200 outline-none focus:border-accent/60"
                  />
                </label>
              ))}
            </div>
          </div>

          <label className="flex items-center justify-between gap-2">
            <span className="text-xs text-stone-400">Separación de fotos</span>
            <span className="flex items-center gap-1">
              <input
                type="number"
                min={0}
                max={20}
                step={0.5}
                value={meta.photoGapMm}
                onChange={(event) => {
                  const value = event.target.valueAsNumber;
                  onChange({ photoGapMm: Number.isFinite(value) ? value : 0 });
                }}
                className="w-16 rounded-md border border-line bg-ink/50 px-2 py-1 text-right font-mono text-sm text-stone-200 outline-none focus:border-accent/60"
              />
              <span className="font-mono text-[10px] text-stone-500">mm</span>
            </span>
          </label>

          <dl className="space-y-1 rounded-lg border border-line/70 bg-ink/30 p-2 font-mono text-[10px] text-stone-500">
            <div className="flex justify-between">
              <dt>Página</dt>
              <dd>
                {size.width} × {size.height} mm
              </dd>
            </div>
            <div className="flex justify-between">
              <dt>Área útil</dt>
              <dd>
                {contentWidthMm(meta).toFixed(1)} × {contentHeightMm(meta).toFixed(1)} mm
              </dd>
            </div>
            <div className="flex justify-between">
              <dt>Foto · 2 col</dt>
              <dd>{photoCellWidthMm(meta, 2).toFixed(1)} mm</dd>
            </div>
            <div className="flex justify-between">
              <dt>Foto · 3 col</dt>
              <dd>{photoCellWidthMm(meta, 3).toFixed(1)} mm</dd>
            </div>
          </dl>
        </div>
      </section>

      <section className="rounded-xl border border-line bg-panel/80 p-3">
        <SectionTitle>Estructura</SectionTitle>
        <div className="mt-2 space-y-2">
          <CheckField
            label="Portada"
            hint="Página inicial con título, autor y fecha"
            checked={meta.cover}
            onChange={(cover) => onChange({ cover })}
          />
          <CheckField
            label="Índice automático"
            hint="Tabla de contenidos generada por Typst"
            checked={meta.toc}
            onChange={(toc) => onChange({ toc })}
          />
        </div>
      </section>
    </aside>
  );
}

function SectionTitle({ children }: { children: React.ReactNode }) {
  return <h2 className="font-mono text-[10px] uppercase tracking-[0.18em] text-accent/80">{children}</h2>;
}

function TextField({
  label,
  value,
  maxLength,
  onChange,
}: {
  label: string;
  value: string;
  maxLength: number;
  onChange: (value: string) => void;
}) {
  return (
    <label className="block">
      <span className="mb-1 block text-[11px] font-medium uppercase tracking-wider text-stone-500">{label}</span>
      <input
        value={value}
        maxLength={maxLength}
        onChange={(event) => onChange(event.target.value)}
        className="w-full rounded-md border border-line bg-ink/50 px-2.5 py-1.5 text-sm text-stone-200 outline-none focus:border-accent/60"
      />
    </label>
  );
}

function CheckField({
  label,
  hint,
  checked,
  onChange,
}: {
  label: string;
  hint: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <label className="flex cursor-pointer items-start gap-2 rounded-lg border border-line/60 bg-ink/30 p-2 transition hover:border-line">
      <input
        type="checkbox"
        checked={checked}
        onChange={(event) => onChange(event.target.checked)}
        className="mt-0.5 h-3.5 w-3.5 accent-[#f97316]"
      />
      <span>
        <span className="block text-xs text-stone-300">{label}</span>
        <span className="block text-[10px] text-stone-500">{hint}</span>
      </span>
    </label>
  );
}
