import { describe, expect, it } from "vitest";

import { formatMm, mmToPt, ptToMm } from "./units";

describe("unidades", () => {
  it("convierte milímetros a puntos", () => {
    expect(mmToPt(25.4)).toBeCloseTo(72, 6);
    expect(mmToPt(210)).toBeCloseTo(595.2756, 3);
  });

  it("convierte puntos a milímetros", () => {
    expect(ptToMm(72)).toBeCloseTo(25.4, 6);
    expect(ptToMm(595.2756)).toBeCloseTo(210, 4);
  });

  it("formatea con una décima y sin ceros sobrantes", () => {
    expect(formatMm(20)).toBe("20 mm");
    expect(formatMm(18.04)).toBe("18 mm");
    expect(formatMm(18.05)).toBe("18.1 mm");
  });
});
