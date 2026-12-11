import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createDebouncer } from "./debounce";

describe("createDebouncer", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("agrupa varias llamadas en una sola ejecución", () => {
    const fn = vi.fn();
    const debounced = createDebouncer(fn, 500);
    debounced("a");
    debounced("b");
    debounced("c");
    expect(fn).not.toHaveBeenCalled();
    expect(debounced.pending()).toBe(true);

    vi.advanceTimersByTime(499);
    expect(fn).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(fn).toHaveBeenCalledTimes(1);
    expect(fn).toHaveBeenCalledWith("c");
    expect(debounced.pending()).toBe(false);
  });

  it("cancel evita la ejecución pendiente", () => {
    const fn = vi.fn();
    const debounced = createDebouncer(fn, 300);
    debounced();
    debounced.cancel();
    vi.advanceTimersByTime(1000);
    expect(fn).not.toHaveBeenCalled();
    expect(debounced.pending()).toBe(false);
  });

  it("flush ejecuta de inmediato los argumentos pendientes", () => {
    const fn = vi.fn();
    const debounced = createDebouncer(fn, 1000);
    debounced(42);
    debounced.flush();
    expect(fn).toHaveBeenCalledTimes(1);
    expect(fn).toHaveBeenCalledWith(42);
    vi.advanceTimersByTime(1000);
    expect(fn).toHaveBeenCalledTimes(1);
  });

  it("flush sin trabajo pendiente no llama a la función", () => {
    const fn = vi.fn();
    const debounced = createDebouncer(fn, 100);
    debounced.flush();
    expect(fn).not.toHaveBeenCalled();
  });

  it("permite volver a programar después de ejecutar", () => {
    const fn = vi.fn();
    const debounced = createDebouncer(fn, 50);
    debounced(1);
    vi.advanceTimersByTime(50);
    debounced(2);
    vi.advanceTimersByTime(50);
    expect(fn.mock.calls).toEqual([[1], [2]]);
  });
});
