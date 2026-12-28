import { useEffect, useRef, useState } from "react";

import { type DebouncedFunction, debounce } from "es-toolkit";

export function useDebouncedValue<T>(value: T, delay = 300): T {
  const [debouncedValue, setDebouncedValue] = useState(value);
  const debouncedUpdateRef = useRef<DebouncedFunction<(value: T) => void> | null>(null);

  useEffect(() => {
    const debouncedUpdate = debounce((next: T) => setDebouncedValue(next), delay);
    debouncedUpdateRef.current = debouncedUpdate;

    return () => {
      debouncedUpdate.cancel();
      if (debouncedUpdateRef.current === debouncedUpdate) {
        debouncedUpdateRef.current = null;
      }
    };
  }, [delay]);

  useEffect(() => {
    debouncedUpdateRef.current?.(value);
  }, [value]);

  return debouncedValue;
}
