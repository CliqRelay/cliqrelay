import { useCallback, useEffect, useRef } from "react";

import { type DebouncedFunction, debounce } from "es-toolkit";

type PendingSave = {
  flush: () => void;
  cancel: () => void;
};

const pendingSavesByStepId = new Map<string, Set<PendingSave>>();

export function flushStepDebouncedSave(stepId: string) {
  pendingSavesByStepId.get(stepId)?.forEach((pending) => pending.flush());
}

export function cancelStepDebouncedSave(stepId: string) {
  pendingSavesByStepId.get(stepId)?.forEach((pending) => pending.cancel());
}

export function useDebouncedSave(
  id: string | undefined | null,
  onSave: (id: string, updates: Record<string, unknown>) => void,
  delay = 600,
) {
  const debouncedFns = useRef<Map<string, DebouncedFunction<(val: unknown) => void>>>(new Map());

  const debouncedSave = useCallback(
    (field: string, value: unknown) => {
      if (!id) return;

      const key = `${id}-${field}`;
      let fn = debouncedFns.current.get(key);
      if (!fn) {
        fn = debounce((val: unknown) => onSave(id, { [field]: val }), delay);
        debouncedFns.current.set(key, fn);
      }
      fn(value);
    },
    [id, onSave, delay],
  );

  useEffect(() => {
    if (!id) return;

    const pending: PendingSave = {
      flush: () => debouncedFns.current.forEach((fn) => fn.flush()),
      cancel: () => debouncedFns.current.forEach((fn) => fn.cancel()),
    };

    let pendingForStep = pendingSavesByStepId.get(id);
    if (!pendingForStep) {
      pendingForStep = new Set();
      pendingSavesByStepId.set(id, pendingForStep);
    }
    pendingForStep.add(pending);

    const fns = debouncedFns.current;
    return () => {
      pendingForStep.delete(pending);
      if (pendingForStep.size === 0) {
        pendingSavesByStepId.delete(id);
      }
      fns.forEach((fn) => {
        fn.cancel();
      });
    };
  }, [id]);

  return debouncedSave;
}
