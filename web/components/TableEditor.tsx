"use client";

import { MAX_TABLE_CELL, MAX_TABLE_COLUMNS, MAX_TABLE_ROWS, type TableBlock } from "@/lib/contract";

interface TableEditorProps {
  block: TableBlock;
  onChange: (block: TableBlock) => void;
}

export default function TableEditor({ block, onChange }: TableEditorProps) {
  const setHeader = (index: number, value: string) => {
    const headers = block.headers.map((header, i) => (i === index ? value : header));
    onChange({ ...block, headers });
  };

  const setCell = (row: number, column: number, value: string) => {
    const rows = block.rows.map((cells, r) =>
      r === row ? cells.map((cell, c) => (c === column ? value : cell)) : cells,
    );
    onChange({ ...block, rows });
  };

  const addRow = () => {
    if (block.rows.length >= MAX_TABLE_ROWS) return;
    onChange({ ...block, rows: [...block.rows, block.headers.map(() => "")] });
  };

  const removeRow = (index: number) => {
    onChange({ ...block, rows: block.rows.filter((_, r) => r !== index) });
  };

  const addColumn = () => {
    if (block.headers.length >= MAX_TABLE_COLUMNS) return;
    onChange({
      ...block,
      headers: [...block.headers, `Columna ${block.headers.length + 1}`],
      rows: block.rows.map((row) => [...row, ""]),
    });
  };

  const removeColumn = (index: number) => {
    if (block.headers.length <= 1) return;
    onChange({
      ...block,
      headers: block.headers.filter((_, i) => i !== index),
      rows: block.rows.map((row) => row.filter((_, i) => i !== index)),
    });
  };

  return (
    <div className="space-y-2">
      <div className="overflow-x-auto rounded-lg border border-line/80">
        <table className="w-full border-collapse text-sm">
          <thead>
            <tr>
              {block.headers.map((header, column) => (
                <th key={column} className="border-b border-line bg-panel-soft/70 p-1.5">
                  <div className="flex items-center gap-1">
                    <input
                      value={header}
                      maxLength={MAX_TABLE_CELL}
                      onChange={(event) => setHeader(column, event.target.value)}
                      aria-label={`Encabezado de la columna ${column + 1}`}
                      className="min-w-24 flex-1 rounded border border-transparent bg-transparent px-1.5 py-1 text-left font-semibold text-stone-100 outline-none focus:border-accent/60 focus:bg-ink/60"
                    />
                    <button
                      type="button"
                      onClick={() => removeColumn(column)}
                      title="Eliminar columna"
                      className="rounded px-1 text-stone-500 hover:bg-red-500/10 hover:text-red-400"
                    >
                      ×
                    </button>
                  </div>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {block.rows.map((row, rowIndex) => (
              <tr key={rowIndex}>
                {row.map((cell, column) => (
                  <td key={column} className="border-b border-line/60 p-1">
                    <input
                      value={cell}
                      maxLength={MAX_TABLE_CELL}
                      onChange={(event) => setCell(rowIndex, column, event.target.value)}
                      aria-label={`Fila ${rowIndex + 1}, columna ${column + 1}`}
                      className="w-full rounded border border-transparent bg-transparent px-1.5 py-1 text-stone-300 outline-none focus:border-accent/60 focus:bg-ink/60"
                    />
                  </td>
                ))}
                <td className="w-8 p-1 text-right">
                  <button
                    type="button"
                    onClick={() => removeRow(rowIndex)}
                    title="Eliminar fila"
                    className="rounded px-1 text-stone-500 hover:bg-red-500/10 hover:text-red-400"
                  >
                    ×
                  </button>
                </td>
              </tr>
            ))}
            {block.rows.length === 0 && (
              <tr>
                <td colSpan={block.headers.length} className="px-3 py-3 text-center text-xs text-stone-500">
                  La tabla no tiene filas de datos.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      <div className="flex flex-wrap gap-2">
        <SmallButton onClick={addRow} disabled={block.rows.length >= MAX_TABLE_ROWS}>
          + Fila
        </SmallButton>
        <SmallButton onClick={addColumn} disabled={block.headers.length >= MAX_TABLE_COLUMNS}>
          + Columna
        </SmallButton>
        <span className="ml-auto self-center font-mono text-[10px] text-stone-500">
          {block.headers.length} columnas · {block.rows.length} filas
        </span>
      </div>
    </div>
  );
}

function SmallButton({
  onClick,
  disabled,
  children,
}: {
  onClick: () => void;
  disabled?: boolean;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      className="rounded-md border border-line bg-panel-soft/70 px-2.5 py-1 text-xs text-stone-300 transition hover:border-accent/50 hover:text-accent disabled:opacity-40"
    >
      {children}
    </button>
  );
}
