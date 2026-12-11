/**
 * Debounce mínimo y comprobable: agrupa llamadas y permite cancelar o forzar
 * la ejecución pendiente (útil al pulsar "Generar PDF" justo después de
 * escribir).
 */
export interface Debouncer<Args extends unknown[]> {
  (...args: Args): void;
  cancel(): void;
  flush(): void;
  pending(): boolean;
}

export interface TimerApi {
  setTimeout(handler: () => void, timeout: number): unknown;
  clearTimeout(handle: unknown): void;
}

export function createDebouncer<Args extends unknown[]>(
  fn: (...args: Args) => void,
  delayMs: number,
  timers: TimerApi = globalThis as unknown as TimerApi,
): Debouncer<Args> {
  let handle: unknown = null;
  let lastArgs: Args | null = null;
  const delay = Math.max(0, delayMs);

  const clear = () => {
    if (handle !== null) {
      timers.clearTimeout(handle);
      handle = null;
    }
  };

  const run = () => {
    handle = null;
    const args = lastArgs;
    lastArgs = null;
    if (args) fn(...args);
  };

  const debounced = ((...args: Args) => {
    lastArgs = args;
    clear();
    handle = timers.setTimeout(run, delay);
  }) as Debouncer<Args>;

  debounced.cancel = () => {
    clear();
    lastArgs = null;
  };

  debounced.flush = () => {
    if (handle === null && lastArgs === null) return;
    clear();
    run();
  };

  debounced.pending = () => handle !== null;

  return debounced;
}
