import { useRef } from "react";

import { XIcon } from "lucide-react";

import type { MaskMode, RedactionBox } from "@repo/data-commons";

import { Button } from "@/components/ui/button";
import { useMaskDrawing } from "@/hooks/useMaskDrawing";
import { cn } from "@/lib/utils";

type Props = {
  boxes: RedactionBox[];
  mode: MaskMode;
  enabled?: boolean;
  zoom?: number;
  className?: string;
  onAdd: (box: RedactionBox) => void;
  onRemove: (index: number) => void;
};

type BoxArea = Pick<RedactionBox, "x" | "y" | "width" | "height">;

const boxStyle = (box: BoxArea) => ({
  left: `${box.x * 100}%`,
  top: `${box.y * 100}%`,
  width: `${box.width * 100}%`,
  height: `${box.height * 100}%`,
});

const boxFill = (mode: MaskMode) =>
  mode === "solid" ? "bg-black" : "bg-white/10 backdrop-blur-md";

export function MaskEditor({
  boxes,
  mode,
  enabled = true,
  zoom = 1,
  className,
  onAdd,
  onRemove,
}: Props) {
  const overlayRef = useRef<HTMLDivElement>(null);

  const { draft, handlePointerDown, handlePointerMove, handlePointerUp, handlePointerCancel } =
    useMaskDrawing({
      containerRef: overlayRef,
      enabled,
      onDraw: (box) => onAdd({ ...box, mode }),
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
          data-slot="mask-box"
          data-mode={box.mode}
          className={cn(
            "pointer-events-none absolute border border-dashed border-red-400",
            boxFill(box.mode),
          )}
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
          data-slot="mask-draft"
          data-mode={mode}
          className={cn("pointer-events-none absolute border border-red-400", boxFill(mode))}
          style={boxStyle(draft)}
        />
      )}
    </div>
  );
}
