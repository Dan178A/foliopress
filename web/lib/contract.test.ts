import { describe, expect, it } from "vitest";

import {
  PAGE_SIZES_MM,
  contentHeightMm,
  contentWidthMm,
  emptyDocument,
  isValidDate,
  isValidAssetId,
  photoCellWidthMm,
  validateDocument,
  type EditorDocument,
} from "./contract";

function docWith(mutate: (doc: EditorDocument) => void): EditorDocument {
  const doc = emptyDocument();
  mutate(doc);
  return doc;
}

describe("geometría en milímetros", () => {
  it("calcula el ancho y alto útil de A4", () => {
    const doc = emptyDocument();
    expect(contentWidthMm(doc.meta)).toBe(174);
    expect(contentHeightMm(doc.meta)).toBe(257);
  });

  it("usa las dimensiones de letter", () => {
    expect(PAGE_SIZES_MM.letter).toEqual({ width: 215.9, height: 279.4 });
  });

  it("reparte la grilla de fotos con la separación del contrato", () => {
    const doc = emptyDocument();
    expect(photoCellWidthMm(doc.meta, 2)).toBe(85);
    expect(photoCellWidthMm(doc.meta, 3)).toBeCloseTo(55.333, 3);
    expect(photoCellWidthMm(doc.meta, 0)).toBe(0);
  });
});

describe("validación del documento", () => {
  it("acepta el documento inicial", () => {
    expect(validateDocument(emptyDocument())).toEqual([]);
  });

  it("exige título", () => {
    const issues = validateDocument(docWith((d) => (d.meta.title = "  ")));
    expect(issues.some((i) => i.path === "meta.title")).toBe(true);
  });

  it("rechaza márgenes fuera de rango", () => {
    const issues = validateDocument(docWith((d) => (d.meta.marginsMm.left = -3)));
    expect(issues.some((i) => i.path === "meta.marginsMm.left")).toBe(true);
  });

  it("rechaza una página sin ancho útil", () => {
    const issues = validateDocument(
      docWith((d) => {
        d.meta.marginsMm.left = 80;
        d.meta.marginsMm.right = 80;
      }),
    );
    expect(issues.some((i) => i.path === "meta.marginsMm")).toBe(true);
  });

  it("valida fechas ISO reales", () => {
    expect(isValidDate("2026-02-29")).toBe(false);
    expect(isValidDate("2024-02-29")).toBe(true);
    expect(isValidDate("2026-13-01")).toBe(false);
    expect(validateDocument(docWith((d) => (d.meta.date = "04/03/2026"))).some((i) => i.path === "meta.date")).toBe(true);
    expect(validateDocument(docWith((d) => (d.meta.date = "2026-03-04")))).toEqual([]);
  });

  it("valida encabezados", () => {
    const doc = docWith((d) => {
      d.blocks = [{ key: "h", type: "heading", level: 4 as unknown as 1, text: "" }];
    });
    const issues = validateDocument(doc);
    expect(issues.some((i) => i.path === "blocks[0].level")).toBe(true);
    expect(issues.some((i) => i.path === "blocks[0].text")).toBe(true);
  });

  it("detecta filas de tabla desalineadas", () => {
    const doc = docWith((d) => {
      d.blocks = [{ key: "t", type: "table", headers: ["a", "b"], rows: [["solo"]] }];
    });
    expect(validateDocument(doc).some((i) => i.path === "blocks[0].rows[0]")).toBe(true);
  });

  it("valida columnas e identificadores de la grilla", () => {
    const doc = docWith((d) => {
      d.blocks = [
        {
          key: "g",
          type: "photo_grid",
          columns: 3,
          items: [{ key: "i", assetId: "../../etc/passwd", caption: "" }],
        },
      ];
    });
    const issues = validateDocument(doc);
    expect(issues.some((i) => i.path === "blocks[0].items[0].assetId")).toBe(true);
  });

  it("acepta UUID v4 y rechaza rutas", () => {
    expect(isValidAssetId("6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02")).toBe(true);
    expect(isValidAssetId("../6f0c4a2e-1d9b-4c3a-8f27-9e5d4b1a7c02.png")).toBe(false);
    expect(isValidAssetId("6F0C4A2E-1D9B-4C3A-8F27-9E5D4B1A7C02")).toBe(false);
  });

  it("rechaza caracteres de control", () => {
    const doc = docWith((d) => {
      d.blocks = [{ key: "p", type: "paragraph", runs: [{ text: "hola\u0000mundo" }] }];
    });
    expect(validateDocument(doc).some((i) => i.path === "blocks[0].runs[0].text")).toBe(true);
  });

  it("permite párrafos vacíos para borradores", () => {
    const doc = docWith((d) => {
      d.blocks = [{ key: "p", type: "paragraph", runs: [] }];
    });
    expect(validateDocument(doc)).toEqual([]);
  });
});
