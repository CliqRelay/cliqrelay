import { useEffect, useRef, useState } from "react";

export function useInlineEditField(
  externalValue: string,
  isEditing: boolean,
  onSave: (value: string) => boolean,
) {
  const [localValue, setLocalValue] = useState(externalValue);
  const beforeEditRef = useRef(externalValue);
  const lastSavedRef = useRef(externalValue);
  const localValueRef = useRef(externalValue);
  const cancelledRef = useRef(false);

  const setValue = (value: string) => {
    localValueRef.current = value;
    setLocalValue(value);
  };

  useEffect(() => {
    if (isEditing) return;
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
    if (!onSave(trimmed)) {
      setValue(lastSavedRef.current);
      return;
    }
    lastSavedRef.current = trimmed;
    setValue(trimmed);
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
