import { PAGE_SIZES_MM, type PageSize } from "./contract";

/** Puntos PostScript por pulgada (1 pt = 1/72 in). */
export const POINTS_PER_INCH = 72;
export const MM_PER_INCH = 25.4;

export function mmToPt(mm: number): number {
  return (mm * POINTS_PER_INCH) / MM_PER_INCH;
}

export function ptToMm(pt: number): number {
  return (pt * MM_PER_INCH) / POINTS_PER_INCH;
}

/** Redondea a una décima de milímetro y elimina el sufijo innecesario. */
export function formatMm(mm: number): string {
  const rounded = Math.round(mm * 10) / 10;
  return Number.isInteger(rounded) ? `${rounded} mm` : `${rounded.toFixed(1)} mm`;
}

export function clampMm(value: number, min = 0, max = 80): number {
  if (!Number.isFinite(value)) return min;
  return Math.min(max, Math.max(min, value));
}

export function pageDimensionsMm(pageSize: PageSize): { width: number; height: number } {
  return PAGE_SIZES_MM[pageSize];
}
