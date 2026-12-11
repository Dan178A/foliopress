import {
  DEFAULT_PHOTO_GAP_MM,
  PAGE_SIZES,
  newKey,
  paragraphText,
  type ContractBlock,
  type ContractDocument,
  type ContractRun,
  type DocumentMeta,
  type EditorBlock,
  type EditorDocument,
  type MarginsMm,
  type PageSize,
  type PhotoItem,
  type Run,
} from "./contract";

/** Convierte el estado del editor (con claves locales) al contrato de la API. */
export function toContract(doc: EditorDocument): ContractDocument {
  return {
    meta: {
      ...doc.meta,
      marginsMm: { ...doc.meta.marginsMm },
    },
    blocks: doc.blocks.map(toContractBlock),
  };
}

function toContractBlock(block: EditorBlock): ContractBlock {
  switch (block.type) {
    case "heading":
      return { type: "heading", level: block.level, text: block.text };
    case "paragraph": {
      const runs = block.runs.filter((run) => run.text !== "").map(toContractRun);
      return {
        type: "paragraph",
        text: paragraphText(block.runs),
        ...(runs.length > 0 ? { runs } : {}),
      };
    }
    case "table":
      return {
        type: "table",
        headers: [...block.headers],
        rows: block.rows.map((row) => [...row]),
      };
    case "photo_grid":
      return {
        type: "photo_grid",
        columns: block.columns,
        items: block.items.map((item) => ({ assetId: item.assetId, caption: item.caption })),
      };
    case "page_break":
      return { type: "page_break" };
  }
}

function toContractRun(run: Run): ContractRun {
  return {
    text: run.text,
    ...(run.bold ? { bold: true } : {}),
    ...(run.italic ? { italic: true } : {}),
    ...(run.strike ? { strike: true } : {}),
  };
}

/** Reconstruye el estado del editor desde la respuesta del servidor. */
export function fromContract(doc: ContractDocument): EditorDocument {
  return {
    meta: normalizeMeta(doc.meta),
    blocks: Array.isArray(doc.blocks) ? doc.blocks.map(fromContractBlock) : [],
  };
}

function fromContractBlock(block: ContractBlock): EditorBlock {
  switch (block.type) {
    case "heading":
      return {
        key: newKey("h"),
        type: "heading",
        level: ([1, 2, 3].includes(block.level) ? block.level : 1) as 1 | 2 | 3,
        text: block.text ?? "",
      };
    case "paragraph": {
      const runs =
        block.runs && block.runs.length > 0
          ? block.runs.map((run) => ({
              text: run.text ?? "",
              ...(run.bold ? { bold: true } : {}),
              ...(run.italic ? { italic: true } : {}),
              ...(run.strike ? { strike: true } : {}),
            }))
          : block.text
            ? [{ text: block.text }]
            : [];
      return { key: newKey("p"), type: "paragraph", runs };
    }
    case "table":
      return {
        key: newKey("t"),
        type: "table",
        headers: [...(block.headers ?? [])],
        rows: (block.rows ?? []).map((row) => [...row]),
      };
    case "photo_grid":
      return {
        key: newKey("g"),
        type: "photo_grid",
        columns: block.columns === 3 ? 3 : 2,
        items: (block.items ?? []).map(
          (item): PhotoItem => ({
            key: newKey("i"),
            assetId: item.assetId ?? "",
            caption: item.caption ?? "",
          }),
        ),
      };
    case "page_break":
      return { key: newKey("pb"), type: "page_break" };
  }
}

function normalizeMeta(meta: DocumentMeta | undefined): DocumentMeta {
  const pageSize: PageSize =
    meta && PAGE_SIZES.includes(meta.pageSize) ? meta.pageSize : "a4";
  const margins: Partial<MarginsMm> = meta?.marginsMm ?? {};
  return {
    title: meta?.title ?? "",
    subtitle: meta?.subtitle ?? "",
    author: meta?.author ?? "",
    orgName: meta?.orgName ?? "",
    date: meta?.date ?? "",
    pageSize,
    marginsMm: {
      top: numberOr(margins.top, 20),
      right: numberOr(margins.right, 18),
      bottom: numberOr(margins.bottom, 20),
      left: numberOr(margins.left, 18),
    },
    cover: meta?.cover ?? true,
    toc: meta?.toc ?? true,
    photoGapMm: numberOr(meta?.photoGapMm, DEFAULT_PHOTO_GAP_MM),
  };
}

function numberOr(value: unknown, fallback: number): number {
  return typeof value === "number" && Number.isFinite(value) ? value : fallback;
}
