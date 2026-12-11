import { useState } from "react";

import { type MaskMode, type RedactionBox, redactionBoxesSchema } from "@repo/data-commons";

import { useApplyRedactions } from "./useApplyRedactions";

const DEFAULT_MASK_MODE: MaskMode = "blur";

export function useStepMask(guideId: string, mediaAssetId?: string) {
  const [isOpen, setIsOpen] = useState(false);
  const [boxes, setBoxes] = useState<RedactionBox[]>([]);
  const [mode, setMode] = useState<MaskMode>(DEFAULT_MASK_MODE);
  const [error, setError] = useState<string | null>(null);
  const [previewUrl, setPreviewUrl] = useState<string | null>(null);
  const [previewVersion, setPreviewVersion] = useState(0);
  const { applyRedactions, isApplying } = useApplyRedactions(guideId);

  const open = () => {
    setBoxes([]);
    setMode(DEFAULT_MASK_MODE);
    setError(null);
    setPreviewUrl(null);
    setPreviewVersion(0);
    setIsOpen(true);
  };

  const close = () => {
    setIsOpen(false);
    setBoxes([]);
    setError(null);
    setPreviewUrl(null);
  };

  const handleOpenChange = (next: boolean) => {
    if (next) {
      open();
      return;
    }

    close();
  };

  const addBox = (box: RedactionBox) => {
    const next = [...boxes, box];
    const result = redactionBoxesSchema.safeParse(next);

    if (!result.success) {
      setError(result.error.issues[0]?.message ?? "Invalid mask");
      return;
    }

    setError(null);
    setBoxes(next);
  };

  const removeBox = (index: number) => {
    setBoxes((current) => current.filter((_, currentIndex) => currentIndex !== index));
    setError(null);
  };

  const apply = async () => {
    if (!mediaAssetId) return;

    try {
      const response = await applyRedactions(mediaAssetId, { boxes });
      setBoxes([]);
      setError(null);
      setPreviewUrl(response.mediaAsset.url ?? null);
      setPreviewVersion((version) => version + 1);
    } catch {
      setError("Could not apply the masks. Try again.");
    }
  };

  return {
    isOpen,
    handleOpenChange,
    boxes,
    mode,
    handleModeChange: setMode,
    error,
    isApplying,
    previewUrl,
    previewVersion,
    addBox,
    removeBox,
    apply,
  };
}
