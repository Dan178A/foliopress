import { describe, expect, it } from "vitest";

import { emptyDocument, type EditorDocument } from "./contract";
import { fromContract, toContract } from "./serialize";

describe("serialización al contrato", () => {
  it("no envía las claves locales de React", () => {
    const json = JSON.stringify(toContract(emptyDocument()));
    expect(json).not.toContain('"key"');
  });

  it("aplana los runs y conserva sus estilos", () => {
    const doc: EditorDocument = {
      ...emptyDocument(),
      blocks: [
        {
          key: "p1",
          type: "paragraph",
          runs: [
            { text: "Hola " },
            { text: "mundo", bold: true },
            { text: "!", italic: true, strike: true },
          ],
        },
      ],
    };
    const block = toContract(doc).blocks[0];
    expect(block).toEqual({
      type: "paragraph",
      text: "Hola mundo!",
      runs: [{ text: "Hola " }, { text: "mundo", bold: true }, { text: "!", italic: true, strike: true }],
    });
  });

  it("omite runs vacíos", () => {
    const doc: EditorDocument = {
      ...emptyDocument(),
      blocks: [{ key: "p1", type: "paragraph", runs: [] }],
    };
    expect(toContract(doc).blocks[0]).toEqual({ type: "paragraph", text: "" });
  });

  it("copia tablas y grillas sin compartir referencias", () => {
    const doc: EditorDocument = {
      ...emptyDocument(),
      blocks: [
        { key: "t", type: "table", headers: ["A"], rows: [["1"]] },
        {
          key: "g",
          type: "photo_grid",
          columns: 2,
          items: [{ key: "i", assetId: "6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02", caption: "Fachada" }],
        },
      ],
    };
    const contract = toContract(doc);
    const table = contract.blocks[0];
    const grid = contract.blocks[1];
    expect(table).toEqual({ type: "table", headers: ["A"], rows: [["1"]] });
    expect(grid).toEqual({
      type: "photo_grid",
      columns: 2,
      items: [{ assetId: "6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02", caption: "Fachada" }],
    });
    if (table.type === "table") table.headers.push("B");
    expect(doc.blocks[0]).toMatchObject({ headers: ["A"] });
  });

  it("mapea saltos de página sin campos extra", () => {
    const doc: EditorDocument = { ...emptyDocument(), blocks: [{ key: "pb", type: "page_break" }] };
    expect(toContract(doc).blocks[0]).toEqual({ type: "page_break" });
  });
});

describe("reconstrucción desde el servidor", () => {
  it("vuelve a generar claves y conserva el contenido", () => {
    const original = emptyDocument();
    const contract = toContract(original);
    const restored = fromContract(contract);
    expect(restored.blocks.map((b) => b.type)).toEqual(original.blocks.map((b) => b.type));
    expect(restored.blocks.every((b) => typeof b.key === "string" && b.key.length > 0)).toBe(true);
    expect(toContract(restored)).toEqual(contract);
  });

  it("convierte párrafos heredados con solo texto", () => {
    const restored = fromContract({
      meta: emptyDocument().meta,
      blocks: [{ type: "paragraph", text: "Solo texto" }],
    });
    expect(restored.blocks[0]).toMatchObject({ type: "paragraph", runs: [{ text: "Solo texto" }] });
  });

  it("normaliza metadatos incompletos", () => {
    const restored = fromContract({
      meta: { title: "T", pageSize: "carta" } as never,
      blocks: [],
    });
    expect(restored.meta.pageSize).toBe("a4");
    expect(restored.meta.marginsMm).toEqual({ top: 20, right: 18, bottom: 20, left: 18 });
    expect(restored.meta.cover).toBe(true);
  });

  it("descarta grillas con columnas no admitidas", () => {
    const restored = fromContract({
      meta: emptyDocument().meta,
      blocks: [{ type: "photo_grid", columns: 4, items: [] }],
    });
    expect(restored.blocks[0]).toMatchObject({ type: "photo_grid", columns: 2 });
  });
});
