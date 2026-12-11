import { describe, expect, it } from "vitest";

import { runsToTiptap, tiptapToRuns, type TiptapDoc } from "./rich-text";

describe("runs → Tiptap", () => {
  it("marca negrita, cursiva y tachado", () => {
    const doc = runsToTiptap([
      { text: "Normal " },
      { text: "fuerte", bold: true },
      { text: " énfasis", italic: true },
      { text: " tachado", strike: true },
    ]);
    expect(doc.content?.[0].content).toEqual([
      { type: "text", text: "Normal " },
      { type: "text", text: "fuerte", marks: [{ type: "bold" }] },
      { type: "text", text: " énfasis", marks: [{ type: "italic" }] },
      { type: "text", text: " tachado", marks: [{ type: "strike" }] },
    ]);
  });

  it("convierte saltos de línea en hardBreak", () => {
    const doc = runsToTiptap([{ text: "uno\ndos" }]);
    expect(doc.content?.[0].content).toEqual([
      { type: "text", text: "uno" },
      { type: "hardBreak" },
      { type: "text", text: "dos" },
    ]);
  });

  it("genera un párrafo vacío sin runs", () => {
    expect(runsToTiptap([]).content).toEqual([{ type: "paragraph", content: [] }]);
  });
});

describe("Tiptap → runs", () => {
  it("reconstruye los estilos y descarta marcas no admitidas", () => {
    const doc: TiptapDoc = {
      type: "doc",
      content: [
        {
          type: "paragraph",
          content: [
            { type: "text", text: "Hola " },
            { type: "text", text: "mundo", marks: [{ type: "bold" }, { type: "underline" }] },
            { type: "text", text: "!", marks: [{ type: "italic" }] },
          ],
        },
      ],
    };
    expect(tiptapToRuns(doc)).toEqual([
      { text: "Hola " },
      { text: "mundo", bold: true },
      { text: "!", italic: true },
    ]);
  });

  it("une fragmentos contiguos con los mismos estilos", () => {
    const doc: TiptapDoc = {
      type: "doc",
      content: [
        {
          type: "paragraph",
          content: [
            { type: "text", text: "a", marks: [{ type: "bold" }] },
            { type: "text", text: "b", marks: [{ type: "bold" }] },
            { type: "text", text: "c" },
          ],
        },
      ],
    };
    expect(tiptapToRuns(doc)).toEqual([{ text: "ab", bold: true }, { text: "c" }]);
  });

  it("traduce hardBreak a salto de línea y separa párrafos", () => {
    const doc: TiptapDoc = {
      type: "doc",
      content: [
        { type: "paragraph", content: [{ type: "text", text: "uno" }, { type: "hardBreak" }, { type: "text", text: "dos" }] },
        { type: "paragraph", content: [{ type: "text", text: "tres" }] },
      ],
    };
    expect(tiptapToRuns(doc)).toEqual([{ text: "uno\ndos\ntres" }]);
  });

  it("tolera documentos vacíos o nulos", () => {
    expect(tiptapToRuns(null)).toEqual([]);
    expect(tiptapToRuns({ type: "doc" })).toEqual([]);
    expect(tiptapToRuns({ type: "doc", content: [{ type: "paragraph" }] })).toEqual([]);
  });
});
