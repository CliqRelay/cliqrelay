import { useRef } from "react";

import { XIcon } from "lucide-react";

import type { RedactionBox } from "@repo/data-commons";

import { Button } from "@/components/ui/button";
import { useMaskDrawing } from "@/hooks/useMaskDrawing";
import { cn } from "@/lib/utils";

type Props = {
  boxes: RedactionBox[];
  enabled?: boolean;
  zoom?: number;
  className?: string;
  onAdd: (box: RedactionBox) => void;
  onRemove: (index: number) => void;
};

const boxStyle = (box: RedactionBox) => ({
  left: `${box.x * 100}%`,
  top: `${box.y * 100}%`,
  width: `${box.width * 100}%`,
  height: `${box.height * 100}%`,
});

export function MaskEditor({ boxes, enabled = true, zoom = 1, className, onAdd, onRemove }: Props) {
  const overlayRef = useRef<HTMLDivElement>(null);

  const { draft, handlePointerDown, handlePointerMove, handlePointerUp, handlePointerCancel } =
    useMaskDrawing({
      containerRef: overlayRef,
      enabled,
      onDraw: onAdd,
    });

  return (
    <div
      ref={overlayRef}
      data-slot="mask-editor"
      className={cn("absolute inset-0 z-5 cursor-crosshair touch-none", className)}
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
            style={{ transform: `scale(${1 / zoom})` }}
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
    </div>
  );
}
