import { useRef, useState } from "react";

import { CheckIcon, ShieldAlertIcon, XIcon } from "lucide-react";

import type { RedactionBox } from "@repo/data-commons";

import { Button } from "@/components/ui/button";
import { useMaskDrawing } from "@/hooks/useMaskDrawing";

type Props = {
  boxes: RedactionBox[];
  error: string | null;
  isApplying: boolean;
  onAdd: (box: RedactionBox) => void;
  onRemove: (index: number) => void;
  onApply: () => void;
  onCancel: () => void;
};

const boxStyle = (box: RedactionBox) => ({
  left: `${box.x * 100}%`,
  top: `${box.y * 100}%`,
  width: `${box.width * 100}%`,
  height: `${box.height * 100}%`,
});

export function MaskEditor({
  boxes,
  error,
  isApplying,
  onAdd,
  onRemove,
  onApply,
  onCancel,
}: Props) {
  const overlayRef = useRef<HTMLDivElement>(null);
  const [confirming, setConfirming] = useState(false);

  const { draft, handlePointerDown, handlePointerMove, handlePointerUp, handlePointerCancel } =
    useMaskDrawing({
      containerRef: overlayRef,
      enabled: !isApplying,
      onDraw: onAdd,
    });

  return (
    <div
      ref={overlayRef}
      data-slot="mask-editor"
      className="absolute inset-0 z-[5] cursor-crosshair touch-none"
      onPointerDown={handlePointerDown}
      onPointerMove={handlePointerMove}
      onPointerUp={handlePointerUp}
      onPointerCancel={handlePointerCancel}
    >
      {boxes.map((box, index) => (
        <div
          key={index}
          className="pointer-events-none absolute border border-dashed border-red-400 bg-white/10 backdrop-blur-md"
          style={boxStyle(box)}
        >
          <Button
            type="button"
            variant="destructive"
            size="icon-xs"
            aria-label="Remove mask"
            className="pointer-events-auto absolute -top-2.5 -right-2.5 rounded-full"
            onPointerDown={(event) => event.stopPropagation()}
            onClick={() => onRemove(index)}
          >
            <XIcon />
          </Button>
        </div>
      ))}

      {draft && (
        <div
          className="pointer-events-none absolute border border-red-400 bg-red-400/20"
          style={boxStyle(draft)}
        />
      )}

      <div
        className="absolute inset-x-0 bottom-0 z-10 flex flex-col gap-2 bg-background/95 p-2 backdrop-blur-sm"
        onPointerDown={(event) => event.stopPropagation()}
      >
        {error && <p className="px-1 text-xs text-destructive">{error}</p>}

        <div className="flex items-center justify-between gap-2">
          <p className="px-1 text-xs text-muted-foreground">
            {boxes.length === 0
              ? "Drag over anything that should be hidden."
              : `${boxes.length} mask${boxes.length === 1 ? "" : "s"} ready`}
          </p>

          <div className="flex items-center gap-1">
            {confirming ? (
              <>
                <span className="text-xs text-muted-foreground">This cannot be undone.</span>
                <Button type="button" size="xs" disabled={isApplying} onClick={onApply}>
                  <ShieldAlertIcon />
                  {isApplying ? "Applying…" : "Confirm"}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="xs"
                  disabled={isApplying}
                  onClick={() => setConfirming(false)}
                >
                  Back
                </Button>
              </>
            ) : (
              <>
                <Button type="button" variant="ghost" size="xs" onClick={onCancel}>
                  Cancel
                </Button>
                <Button
                  type="button"
                  size="xs"
                  disabled={boxes.length === 0 || isApplying}
                  onClick={() => setConfirming(true)}
                >
                  <CheckIcon />
                  Apply
                </Button>
              </>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
