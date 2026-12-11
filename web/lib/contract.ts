/**
 * Contrato compartido entre el editor y el servidor.
 *
 * Todas las medidas físicas están en milímetros. Este módulo replica en
 * TypeScript las reglas de validación del servidor para dar feedback inmediato
 * sin enviar documentos inválidos.
 */

export const PAGE_SIZES = ["a4", "letter"] as const;
export type PageSize = (typeof PAGE_SIZES)[number];

export const PAGE_SIZES_MM: Record<PageSize, { width: number; height: number }> = {
  a4: { width: 210, height: 297 },
  letter: { width: 215.9, height: 279.4 },
};

export const MAX_BLOCKS = 2000;
export const MAX_TEXT = 20000;
export const MAX_HEADING = 300;
export const MAX_CAPTION = 600;
export const MAX_TABLE_CELL = 1000;
export const MAX_TABLE_ROWS = 500;
export const MAX_TABLE_COLUMNS = 8;
export const MAX_GRID_ITEMS = 60;
export const MAX_RUNS = 400;
export const MAX_MARGIN_MM = 80;
export const MIN_CONTENT_WIDTH_MM = 60;
export const MIN_CONTENT_HEIGHT_MM = 40;
export const DEFAULT_PHOTO_GAP_MM = 4;

export interface MarginsMm {
  top: number;
  right: number;
  bottom: number;
  left: number;
}

export interface DocumentMeta {
  title: string;
  subtitle: string;
  author: string;
  orgName: string;
  date: string;
  pageSize: PageSize;
  marginsMm: MarginsMm;
  cover: boolean;
  toc: boolean;
  photoGapMm: number;
}

export interface Run {
  text: string;
  bold?: boolean;
  italic?: boolean;
  strike?: boolean;
}

interface BlockBase {
  key: string;
}

export interface HeadingBlock extends BlockBase {
  type: "heading";
  level: 1 | 2 | 3;
  text: string;
}

export interface ParagraphBlock extends BlockBase {
  type: "paragraph";
  runs: Run[];
}

export interface TableBlock extends BlockBase {
  type: "table";
  headers: string[];
  rows: string[][];
}

export interface PhotoItem {
  key: string;
  assetId: string;
  caption: string;
}

export interface PhotoGridBlock extends BlockBase {
  type: "photo_grid";
  columns: 2 | 3;
  items: PhotoItem[];
}

export interface PageBreakBlock extends BlockBase {
  type: "page_break";
}

export type EditorBlock =
  | HeadingBlock
  | ParagraphBlock
  | TableBlock
  | PhotoGridBlock
  | PageBreakBlock;

export interface EditorDocument {
  meta: DocumentMeta;
  blocks: EditorBlock[];
}

// --- Forma exacta que viaja por la API -------------------------------

export interface ContractRun {
  text: string;
  bold?: boolean;
  italic?: boolean;
  strike?: boolean;
}

export interface ContractPhotoItem {
  assetId: string;
  caption?: string;
}

export type ContractBlock =
  | { type: "heading"; level: number; text: string }
  | { type: "paragraph"; text: string; runs?: ContractRun[] }
  | { type: "table"; headers: string[]; rows: string[][] }
  | { type: "photo_grid"; columns: number; items: ContractPhotoItem[] }
  | { type: "page_break" };

export interface ContractDocument {
  meta: DocumentMeta;
  blocks: ContractBlock[];
}

// --- Identificadores y documento inicial ------------------------------

let keyCounter = 0;

/** Genera una clave local para React; nunca se envía al servidor. */
export function newKey(prefix = "b"): string {
  keyCounter += 1;
  const cryptoObj = globalThis.crypto as Crypto | undefined;
  const random =
    cryptoObj && typeof cryptoObj.randomUUID === "function"
      ? cryptoObj.randomUUID().replace(/-/g, "").slice(0, 10)
      : Math.random().toString(36).slice(2, 12);
  return `${prefix}-${Date.now().toString(36)}-${keyCounter}-${random}`;
}

export function createParagraph(text = ""): ParagraphBlock {
  return {
    key: newKey("p"),
    type: "paragraph",
    runs: text ? [{ text }] : [],
  };
}

export function createHeading(level: 1 | 2 | 3 = 1, text = ""): HeadingBlock {
  return { key: newKey("h"), type: "heading", level, text };
}

export function emptyDocument(): EditorDocument {
  return {
    meta: {
      title: "Informe de inspección",
      subtitle: "Relevamiento y diagnóstico",
      author: "",
      orgName: "Estudio Folio",
      date: "",
      pageSize: "a4",
      marginsMm: { top: 20, right: 18, bottom: 20, left: 18 },
      cover: true,
      toc: true,
      photoGapMm: DEFAULT_PHOTO_GAP_MM,
    },
    blocks: [
      createHeading(1, "Introducción"),
      createParagraph("Describe el alcance del informe y el contexto del relevamiento."),
      createHeading(2, "Hallazgos"),
      {
        key: newKey("t"),
        type: "table",
        headers: ["Ítem", "Estado", "Observación"],
        rows: [
          ["Fachada norte", "Con observaciones", "Humedad ascendente"],
          ["Cubierta", "Sin observaciones", "—"],
        ],
      },
      { key: newKey("pb"), type: "page_break" },
      createHeading(2, "Evidencia fotográfica"),
      {
        key: newKey("g"),
        type: "photo_grid",
        columns: 2,
        items: [],
      },
    ],
  };
}

// --- Utilidades de texto ----------------------------------------------

/** Devuelve el texto plano de un párrafo (runs o campo heredado). */
export function paragraphText(runs: Run[] | undefined, fallback = ""): string {
  if (!runs || runs.length === 0) return fallback;
  return runs.map((r) => r.text).join("");
}

/** Longitud en puntos de código, equivalente a los runes del servidor. */
export function runeLength(value: string): number {
  return [...value].length;
}

const CONTROL_CHARS = /[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F]/;

// --- Validación --------------------------------------------------------

export interface ValidationIssue {
  path: string;
  message: string;
}

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

export function isValidAssetId(value: string): boolean {
  return UUID_RE.test(value);
}

export function isValidDate(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const [year, month, day] = value.split("-").map(Number);
  const date = new Date(Date.UTC(year, month - 1, day));
  return (
    date.getUTCFullYear() === year &&
    date.getUTCMonth() === month - 1 &&
    date.getUTCDate() === day
  );
}

export function contentWidthMm(meta: DocumentMeta): number {
  const size = PAGE_SIZES_MM[meta.pageSize];
  return size.width - meta.marginsMm.left - meta.marginsMm.right;
}

export function contentHeightMm(meta: DocumentMeta): number {
  const size = PAGE_SIZES_MM[meta.pageSize];
  return size.height - meta.marginsMm.top - meta.marginsMm.bottom;
}

export function photoCellWidthMm(meta: DocumentMeta, columns: number): number {
  if (columns <= 0) return 0;
  return (contentWidthMm(meta) - meta.photoGapMm * (columns - 1)) / columns;
}

class Validator {
  readonly issues: ValidationIssue[] = [];

  add(path: string, message: string): void {
    this.issues.push({ path, message });
  }

  text(path: string, value: string, max: number, multiline: boolean): void {
    if (runeLength(value) > max) {
      this.add(path, `supera el máximo de ${max} caracteres`);
    }
    if (CONTROL_CHARS.test(value)) {
      this.add(path, "contiene caracteres de control no permitidos");
      return;
    }
    if (!multiline && /[\r\n]/.test(value)) {
      this.add(path, "no admite saltos de línea");
    }
  }
}

export function validateDocument(doc: EditorDocument): ValidationIssue[] {
  const v = new Validator();
  const meta = doc.meta;

  v.text("meta.title", meta.title, MAX_HEADING, false);
  if (meta.title.trim() === "") v.add("meta.title", "es obligatorio");
  v.text("meta.subtitle", meta.subtitle, MAX_HEADING, false);
  v.text("meta.author", meta.author, MAX_HEADING, false);
  v.text("meta.orgName", meta.orgName, MAX_HEADING, false);

  if (meta.date !== "" && !isValidDate(meta.date)) {
    v.add("meta.date", "debe tener el formato YYYY-MM-DD");
  }
  if (!PAGE_SIZES.includes(meta.pageSize)) {
    v.add("meta.pageSize", 'debe ser "a4" o "letter"');
  }

  const margins: Array<[keyof MarginsMm, number]> = [
    ["top", meta.marginsMm.top],
    ["right", meta.marginsMm.right],
    ["bottom", meta.marginsMm.bottom],
    ["left", meta.marginsMm.left],
  ];
  for (const [name, value] of margins) {
    if (!Number.isFinite(value) || value < 0 || value > MAX_MARGIN_MM) {
      v.add(`meta.marginsMm.${name}`, `debe estar entre 0 y ${MAX_MARGIN_MM} mm`);
    }
  }
  if (PAGE_SIZES.includes(meta.pageSize)) {
    const width = contentWidthMm(meta);
    const height = contentHeightMm(meta);
    if (width < MIN_CONTENT_WIDTH_MM) {
      v.add("meta.marginsMm", `el ancho útil es ${width.toFixed(1)} mm; se requieren al menos ${MIN_CONTENT_WIDTH_MM} mm`);
    }
    if (height < MIN_CONTENT_HEIGHT_MM) {
      v.add("meta.marginsMm", `el alto útil es ${height.toFixed(1)} mm; se requieren al menos ${MIN_CONTENT_HEIGHT_MM} mm`);
    }
  }
  if (!Number.isFinite(meta.photoGapMm) || meta.photoGapMm < 0 || meta.photoGapMm > 20) {
    v.add("meta.photoGapMm", "debe estar entre 0 y 20 mm");
  }

  if (doc.blocks.length > MAX_BLOCKS) {
    v.add("blocks", `no puede haber más de ${MAX_BLOCKS} bloques`);
  }

  doc.blocks.forEach((block, index) => validateBlock(v, block, `blocks[${index}]`));

  return v.issues;
}

function validateBlock(v: Validator, block: EditorBlock, path: string): void {
  switch (block.type) {
    case "heading":
      if (![1, 2, 3].includes(block.level)) v.add(`${path}.level`, "debe estar entre 1 y 3");
      if (block.text.trim() === "") v.add(`${path}.text`, "es obligatorio en un encabezado");
      v.text(`${path}.text`, block.text, MAX_HEADING, false);
      break;
    case "paragraph": {
      if (block.runs.length > MAX_RUNS) v.add(`${path}.runs`, `no puede haber más de ${MAX_RUNS} fragmentos`);
      let total = 0;
      block.runs.forEach((run, i) => {
        v.text(`${path}.runs[${i}].text`, run.text, MAX_TEXT, true);
        total += runeLength(run.text);
      });
      if (total > MAX_TEXT) v.add(`${path}.runs`, `el texto total supera ${MAX_TEXT} caracteres`);
      break;
    }
    case "table": {
      if (block.headers.length === 0) v.add(`${path}.headers`, "la tabla necesita al menos una columna");
      if (block.headers.length > MAX_TABLE_COLUMNS)
        v.add(`${path}.headers`, `no puede haber más de ${MAX_TABLE_COLUMNS} columnas`);
      block.headers.forEach((header, i) => v.text(`${path}.headers[${i}]`, header, MAX_TABLE_CELL, false));
      if (block.rows.length > MAX_TABLE_ROWS) v.add(`${path}.rows`, `no puede haber más de ${MAX_TABLE_ROWS} filas`);
      block.rows.forEach((row, i) => {
        if (row.length !== block.headers.length) {
          v.add(`${path}.rows[${i}]`, `tiene ${row.length} celdas y la tabla define ${block.headers.length} columnas`);
        }
        row.forEach((cell, j) => v.text(`${path}.rows[${i}][${j}]`, cell, MAX_TABLE_CELL, true));
      });
      break;
    }
    case "photo_grid": {
      if (block.columns !== 2 && block.columns !== 3) v.add(`${path}.columns`, "debe ser 2 o 3");
      if (block.items.length > MAX_GRID_ITEMS)
        v.add(`${path}.items`, `no puede haber más de ${MAX_GRID_ITEMS} fotos`);
      block.items.forEach((item, i) => {
        if (!isValidAssetId(item.assetId)) {
          v.add(`${path}.items[${i}].assetId`, "debe ser un identificador UUID válido");
        }
        v.text(`${path}.items[${i}].caption`, item.caption, MAX_CAPTION, true);
      });
      break;
    }
    case "page_break":
      break;
    default:
      v.add(`${path}.type`, "tipo de bloque desconocido");
  }
}
