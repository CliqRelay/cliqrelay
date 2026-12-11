import { useState } from "react";

import { CheckIcon, ShieldAlertIcon, XIcon, ZoomInIcon, ZoomOutIcon } from "lucide-react";

import type { MaskMode, RedactionBox } from "@repo/data-commons";

import { MaskEditor } from "./mask-editor";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useMaskZoom } from "@/hooks/useMaskZoom";
import { cn } from "@/lib/utils";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  src: string;
  alt: string;
  imageKey?: string | number;
  boxes: RedactionBox[];
  mode: MaskMode;
  error: string | null;
  isApplying: boolean;
  onModeChange: (mode: MaskMode) => void;
  onAdd: (box: RedactionBox) => void;
  onRemove: (index: number) => void;
  onApply: () => Promise<void>;
};

export function StepMaskDialog({
  open,
  onOpenChange,
  src,
  alt,
  imageKey,
  boxes,
  mode,
  error,
  isApplying,
  onModeChange,
  onAdd,
  onRemove,
  onApply,
}: Props) {
  const [confirming, setConfirming] = useState(false);
  const {
    viewportRef,
    contentRef,
    scale,
    canZoomIn,
    canZoomOut,
    transformStyle,
    zoomIn,
    zoomOut,
    reset,
    isSpaceHeld,
    isPanning,
    canPan,
    panPointerHandlers,
  } = useMaskZoom();

  const handleOpenChange = (next: boolean) => {
    if (!next) {
      setConfirming(false);
      reset();
    }
    onOpenChange(next);
  };

  const handleConfirm = async () => {
    try {
      await onApply();
      reset();
    } finally {
      setConfirming(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="top-0 left-0 flex h-dvh w-screen max-w-none translate-x-0 translate-y-0 flex-col gap-0 rounded-none border-0 p-0 sm:max-w-none"
        onClick={(event) => event.stopPropagation()}
      >
        <DialogHeader className="flex flex-row items-center justify-between gap-4 border-b px-4 py-3 text-left">
          <div className="flex flex-col gap-1">
            <DialogTitle>Mask screenshot</DialogTitle>
            <DialogDescription>
              Drag over anything that should be hidden, then apply. Scroll to zoom, hold Space and
              drag to pan.
            </DialogDescription>
          </div>
          <div className="flex items-center gap-2">
            <div className="flex items-center gap-1 rounded-md border bg-background p-0.5">
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label="Zoom out"
                disabled={!canZoomOut}
                onClick={zoomOut}
              >
                <ZoomOutIcon />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="xs"
                aria-label="Reset zoom"
                className="min-w-12 tabular-nums"
                onClick={reset}
              >
                {Math.round(scale * 100)}%
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                aria-label="Zoom in"
                disabled={!canZoomIn}
                onClick={zoomIn}
              >
                <ZoomInIcon />
              </Button>
            </div>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="Close mask dialog"
              onClick={() => handleOpenChange(false)}
            >
              <XIcon />
            </Button>
          </div>
        </DialogHeader>

        <div
          ref={viewportRef}
          data-slot="mask-viewport"
          className={cn(
            "flex min-h-0 flex-1 items-center justify-center overflow-hidden bg-muted/30 p-4",
            canPan && (isPanning ? "cursor-grabbing" : "cursor-grab"),
          )}
          {...panPointerHandlers}
        >
          <div
            ref={contentRef}
            data-slot="mask-content"
            className="relative inline-block origin-top-left will-change-transform"
            style={{ transform: transformStyle }}
          >
            <img
              key={imageKey}
              src={src}
              alt={alt}
              draggable={false}
              className="block max-h-[calc(100dvh-12rem)] max-w-full object-contain"
            />
            <MaskEditor
              boxes={boxes}
              mode={mode}
              enabled={!isApplying && !isSpaceHeld}
              zoom={scale}
              className={canPan ? (isPanning ? "cursor-grabbing" : "cursor-grab") : undefined}
              onAdd={onAdd}
              onRemove={onRemove}
            />
          </div>
        </div>

        <DialogFooter className="flex flex-row items-center justify-between gap-3 border-t px-4 py-3 sm:justify-between">
          <div className="flex min-w-0 items-center gap-3">
            <p className={cn("text-xs", error ? "text-destructive" : "text-muted-foreground")}>
              {error ??
                (boxes.length === 0
                  ? "Drag over anything that should be hidden."
                  : `${boxes.length} mask${boxes.length === 1 ? "" : "s"} ready`)}
            </p>

            <Select
              value={mode}
              onValueChange={(value) => onModeChange(value as MaskMode)}
              disabled={isApplying}
            >
              <SelectTrigger size="sm" aria-label="Mask type" className="w-32 shrink-0">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="blur">Blur</SelectItem>
                <SelectItem value="solid">Solid black</SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div className="flex items-center gap-2">
            {confirming ? (
              <>
                <span className="text-xs text-muted-foreground">This cannot be undone.</span>
                <Button type="button" size="sm" disabled={isApplying} onClick={handleConfirm}>
                  <ShieldAlertIcon />
                  {isApplying ? "Applying…" : "Confirm"}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={isApplying}
                  onClick={() => setConfirming(false)}
                >
                  Back
                </Button>
              </>
            ) : (
              <>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => handleOpenChange(false)}
                >
                  Cancel
                </Button>
                <Button
                  type="button"
                  size="sm"
                  disabled={boxes.length === 0 || isApplying}
                  onClick={() => setConfirming(true)}
                >
                  <CheckIcon />
                  Apply
                </Button>
              </>
            )}
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
