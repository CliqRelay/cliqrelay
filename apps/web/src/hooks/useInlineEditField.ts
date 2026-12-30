import { useEffect, useRef, useState } from "react";

import { toast } from "@/lib/toast";

export type InlineEditSaveResult = boolean | void | Promise<boolean | void>;

export type InlineEditField = {
  localValue: string;
  startEditing: () => void;
  handleChange: (value: string) => void;
  save: () => void;
  cancelEditing: () => void;
};

function isPromiseLike(value: unknown): value is PromiseLike<boolean | void> {
  return (
    typeof value === "object" &&
    value !== null &&
    "then" in value &&
    typeof value.then === "function"
  );
}

export function useInlineEditField(
  externalValue: string,
  isEditing: boolean,
  onSave: (value: string) => InlineEditSaveResult,
): InlineEditField {
  const [localValue, setLocalValue] = useState(externalValue);
  const beforeEditRef = useRef(externalValue);
  const lastSavedRef = useRef(externalValue);
  const localValueRef = useRef(externalValue);
  const cancelledRef = useRef(false);
  const pendingSaveRef = useRef<string | null>(null);

  const setValue = (value: string) => {
    localValueRef.current = value;
    setLocalValue(value);
  };

  useEffect(() => {
    if (isEditing || pendingSaveRef.current !== null) return;
    if (externalValue !== lastSavedRef.current) {
      setValue(externalValue);
      lastSavedRef.current = externalValue;
    }
  }, [externalValue, isEditing]);

  const startEditing = () => {
    beforeEditRef.current = localValueRef.current;
    cancelledRef.current = false;
  };

  const handleChange = (value: string) => {
    setValue(value);
  };

  const save = () => {
    if (cancelledRef.current) return;
    const trimmed = localValueRef.current.trim();
    if (trimmed === lastSavedRef.current) {
      setValue(trimmed);
      return;
    }
    const previousValue = lastSavedRef.current;
    lastSavedRef.current = trimmed;
    pendingSaveRef.current = trimmed;
    setValue(trimmed);

    const clearPending = () => {
      if (pendingSaveRef.current === trimmed) {
        pendingSaveRef.current = null;
      }
    };

    const rollback = () => {
      if (cancelledRef.current) return;
      if (lastSavedRef.current === trimmed) {
        lastSavedRef.current = previousValue;
      }
      if (localValueRef.current === trimmed) {
        setValue(previousValue);
      }
    };

    let result: InlineEditSaveResult;
    try {
      result = onSave(trimmed);
    } catch (error) {
      clearPending();
      rollback();
      toast.error("Error", {
        description: error instanceof Error ? error.message : "Failed to save",
      });
      return;
    }
    if (isPromiseLike(result)) {
      Promise.resolve(result).then(
        (saved) => {
          clearPending();
          if (saved === false) rollback();
        },
        (error: unknown) => {
          clearPending();
          rollback();
          toast.error("Error", {
            description: error instanceof Error ? error.message : "Failed to save",
          });
        },
      );
    } else {
      clearPending();
      if (result === false) rollback();
    }
  };

  const cancelEditing = () => {
    cancelledRef.current = true;
    setValue(beforeEditRef.current);
  };

  const saveRef = useRef(save);
  useEffect(() => {
    saveRef.current = save;
  });

  useEffect(
    () => () => {
      saveRef.current();
    },
    [],
  );

  return {
    localValue,
    startEditing,
    handleChange,
    save,
    cancelEditing,
  };
}
