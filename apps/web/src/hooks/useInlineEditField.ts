import { useEffect, useRef, useState } from "react";

export function useInlineEditField(
  externalValue: string,
  isEditing: boolean,
  onSave: (value: string) => void,
) {
  const [localValue, setLocalValue] = useState(externalValue);
  const beforeEditRef = useRef(externalValue);
  const lastSavedRef = useRef(externalValue);

  useEffect(() => {
    if (isEditing) return;
    if (externalValue !== lastSavedRef.current) {
      setLocalValue(externalValue);
      lastSavedRef.current = externalValue;
    }
  }, [externalValue, isEditing]);

  const startEditing = () => {
    beforeEditRef.current = localValue;
  };

  const handleChange = (value: string) => {
    setLocalValue(value);
  };

  const save = () => {
    const trimmed = localValue.trim();
    setLocalValue(trimmed);
    if (trimmed !== lastSavedRef.current) {
      onSave(trimmed);
      lastSavedRef.current = trimmed;
    }
  };

  const cancelEditing = () => {
    setLocalValue(beforeEditRef.current);
  };

  return {
    localValue,
    setLocalValue,
    beforeEditRef,
    startEditing,
    handleChange,
    save,
    cancelEditing,
  };
}
