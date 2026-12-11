import type { Run } from "./contract";

/**
 * Conversión entre el modelo de runs del contrato y el JSON de Tiptap.
 *
 * El editor solo permite negrita, cursiva y tachado, de modo que cualquier
 * otra marca se descarta de forma explícita al serializar.
 */

export interface TiptapMark {
  type: string;
}

export interface TiptapTextNode {
  type: "text";
  text: string;
  marks?: TiptapMark[];
}

export interface TiptapHardBreak {
  type: "hardBreak";
}

export type TiptapInline = TiptapTextNode | TiptapHardBreak;

export interface TiptapParagraph {
  type: "paragraph";
  content?: TiptapInline[];
}

export interface TiptapDoc {
  type: "doc";
  content?: TiptapParagraph[];
}

const ALLOWED_MARKS = new Set(["bold", "italic", "strike"]);

function marksFor(run: Run): TiptapMark[] {
  const marks: TiptapMark[] = [];
  if (run.bold) marks.push({ type: "bold" });
  if (run.italic) marks.push({ type: "italic" });
  if (run.strike) marks.push({ type: "strike" });
  return marks;
}

export function runsToTiptap(runs: Run[]): TiptapDoc {
  const content: TiptapInline[] = [];
  for (const run of runs) {
    const parts = run.text.split("\n");
    parts.forEach((part, index) => {
      if (index > 0) content.push({ type: "hardBreak" });
      if (part === "") return;
      const marks = marksFor(run);
      content.push(marks.length > 0 ? { type: "text", text: part, marks } : { type: "text", text: part });
    });
  }
  return { type: "doc", content: [{ type: "paragraph", content }] };
}

export function tiptapToRuns(doc: TiptapDoc | null | undefined): Run[] {
  const runs: Run[] = [];
  const paragraphs = doc?.content ?? [];
  paragraphs.forEach((paragraph, index) => {
    if (index > 0) appendRun(runs, "\n", {});
    const inline = paragraph.content ?? [];
    for (const node of inline) {
      if (node.type === "hardBreak") {
        appendRun(runs, "\n", {});
        continue;
      }
      if (node.type !== "text" || typeof node.text !== "string" || node.text === "") continue;
      appendRun(runs, node.text, styleOf(node));
    }
  });
  return runs;
}

function styleOf(node: TiptapTextNode): Omit<Run, "text"> {
  const style: Omit<Run, "text"> = {};
  for (const mark of node.marks ?? []) {
    if (!ALLOWED_MARKS.has(mark.type)) continue;
    if (mark.type === "bold") style.bold = true;
    if (mark.type === "italic") style.italic = true;
    if (mark.type === "strike") style.strike = true;
  }
  return style;
}

function appendRun(runs: Run[], text: string, style: Omit<Run, "text">): void {
  const last = runs[runs.length - 1];
  if (last && sameStyle(last, style)) {
    last.text += text;
    return;
  }
  runs.push({ text, ...style });
}

function sameStyle(a: Run, b: Omit<Run, "text">): boolean {
  return Boolean(a.bold) === Boolean(b.bold) && Boolean(a.italic) === Boolean(b.italic) && Boolean(a.strike) === Boolean(b.strike);
}
