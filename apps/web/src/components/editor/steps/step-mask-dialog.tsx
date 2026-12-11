import { useState } from "react";

import { CheckIcon, ShieldAlertIcon, XIcon } from "lucide-react";

import type { RedactionBox } from "@repo/data-commons";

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
import { cn } from "@/lib/utils";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  src: string;
  alt: string;
  imageKey?: string | number;
  boxes: RedactionBox[];
  error: string | null;
  isApplying: boolean;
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
  error,
  isApplying,
  onAdd,
  onRemove,
  onApply,
}: Props) {
  const [confirming, setConfirming] = useState(false);

  const handleOpenChange = (next: boolean) => {
    if (!next) {
      setConfirming(false);
    }
    onOpenChange(next);
  };

  const handleConfirm = async () => {
    try {
      await onApply();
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
              Drag over anything that should be hidden, then apply.
            </DialogDescription>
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
        </DialogHeader>

        <div className="flex min-h-0 flex-1 items-center justify-center overflow-hidden bg-muted/30 p-4">
          <div className="relative inline-block">
            <img
              key={imageKey}
              src={src}
              alt={alt}
              draggable={false}
              className="block max-h-[calc(100dvh-12rem)] max-w-full object-contain"
            />
            <MaskEditor boxes={boxes} enabled={!isApplying} onAdd={onAdd} onRemove={onRemove} />
          </div>
        </div>

        <DialogFooter className="flex flex-row items-center justify-between gap-3 border-t px-4 py-3 sm:justify-between">
          <p className={cn("text-xs", error ? "text-destructive" : "text-muted-foreground")}>
            {error ??
              (boxes.length === 0
                ? "Drag over anything that should be hidden."
                : `${boxes.length} mask${boxes.length === 1 ? "" : "s"} ready`)}
          </p>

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
