"use client";

import { docxUrl } from "@/lib/api";
import type { ValidationIssue } from "@/lib/contract";

import type { EditorStatus } from "./status";

interface PreviewPaneProps {
  status: EditorStatus;
  preview: { url: string; pages: number | null } | null;
  reportId: string | null;
  onCompile: () => void;
}

export default function PreviewPane({ status, preview, reportId, onCompile }: PreviewPaneProps) {
  const compiling = status.kind === "saving";
  return (
    <section className="flex min-h-[540px] flex-col overflow-hidden rounded-xl border border-line bg-panel/80">
      <header className="flex flex-wrap items-center gap-2 border-b border-line px-3 py-2">
        <h2 className="font-mono text-[10px] uppercase tracking-[0.18em] text-accent/80">Vista previa PDF</h2>
        {status.kind === "ready" && status.pages !== null && (
          <span className="rounded-full border border-accent/40 bg-accent/10 px-2 py-0.5 font-mono text-[10px] text-accent">
            {status.pages} {status.pages === 1 ? "página" : "páginas"}
          </span>
        )}
        {compiling && <span className="font-mono text-[10px] text-stone-500">compilando…</span>}
        <div className="ml-auto flex items-center gap-1.5">
          {reportId && (
            <a
              href={docxUrl(reportId)}
              className="rounded-md border border-line bg-panel-soft/70 px-2.5 py-1 text-xs text-stone-300 transition hover:border-accent/50 hover:text-accent"
            >
              Descargar DOCX
            </a>
          )}
          <button
            type="button"
            onClick={onCompile}
            disabled={compiling}
            className="rounded-md border border-accent/60 bg-accent/15 px-2.5 py-1 text-xs font-medium text-accent transition hover:bg-accent/25 disabled:opacity-40"
          >
            {compiling ? "Compilando…" : "Generar PDF"}
          </button>
        </div>
      </header>

      {(status.kind === "invalid" || status.kind === "error") && (
        <div className="border-b border-red-500/20 bg-red-500/5 px-3 py-2">
          <p className="text-xs font-medium text-red-300">
            {status.kind === "error" ? status.message : "El documento tiene problemas de validación."}
          </p>
          {status.issues.length > 0 && <IssueList issues={status.issues} />}
        </div>
      )}

      <div className="relative flex-1 bg-ink/60">
        {preview ? (
          <iframe
            key={preview.url}
            src={preview.url}
            title="Vista previa del PDF"
            className="h-full min-h-[480px] w-full border-0"
          />
        ) : (
          <div className="grid h-full place-items-center px-6 py-16 text-center">
            <div className="max-w-sm space-y-2">
              <div className="mx-auto grid h-12 w-12 place-items-center rounded-xl border border-accent/30 bg-accent/10 font-mono text-sm text-accent">
                PDF
              </div>
              <p className="text-sm text-stone-300">Aún no hay vista previa.</p>
              <p className="text-xs text-stone-500">
                Edita el documento: se guarda y compila automáticamente tras una pausa. También puedes forzarlo con
                «Generar PDF».
              </p>
              {!reportId && (
                <p className="font-mono text-[10px] text-stone-600">
                  Servidor esperado en {process.env.NEXT_PUBLIC_API_BASE ?? "http://localhost:8081"}
                </p>
              )}
            </div>
          </div>
        )}
      </div>
    </section>
  );
}

function IssueList({ issues }: { issues: ValidationIssue[] }) {
  const visible = issues.slice(0, 8);
  return (
    <ul className="mt-1.5 space-y-0.5 font-mono text-[10px] text-red-300/90">
      {visible.map((issue, index) => (
        <li key={`${issue.path}-${index}`}>
          <span className="text-red-400">{issue.path}</span>: {issue.message}
        </li>
      ))}
      {issues.length > visible.length && <li>… y {issues.length - visible.length} más</li>}
    </ul>
  );
}
