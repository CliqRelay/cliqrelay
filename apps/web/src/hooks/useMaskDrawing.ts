import { type PointerEvent as ReactPointerEvent, type RefObject, useRef, useState } from "react";

import { MIN_REDACTION_BOX_SIZE, type RedactionBox } from "@repo/data-commons";

type Point = { x: number; y: number };
type Draft = { start: Point; current: Point };
type DrawnBox = Omit<RedactionBox, "mode">;

const clamp01 = (value: number) => Math.min(1, Math.max(0, value));

const toBox = (draft: Draft): DrawnBox => ({
  x: Math.min(draft.start.x, draft.current.x),
  y: Math.min(draft.start.y, draft.current.y),
  width: Math.abs(draft.current.x - draft.start.x),
  height: Math.abs(draft.current.y - draft.start.y),
});

type MaskDrawingOptions = {
  containerRef: RefObject<HTMLElement | null>;
  enabled?: boolean;
  onDraw: (box: DrawnBox) => void;
};

export function useMaskDrawing({ containerRef, enabled = true, onDraw }: MaskDrawingOptions) {
  const [draft, setDraft] = useState<DrawnBox | null>(null);
  const draftRef = useRef<Draft | null>(null);

  const toPoint = (event: ReactPointerEvent<HTMLElement>): Point | null => {
    const rect = containerRef.current?.getBoundingClientRect();
    if (!rect || rect.width <= 0 || rect.height <= 0) return null;
    return {
      x: clamp01((event.clientX - rect.left) / rect.width),
      y: clamp01((event.clientY - rect.top) / rect.height),
    };
  };

  const paintDraft = (next: Draft) => {
    draftRef.current = next;
    setDraft(toBox(next));
  };

  const handlePointerDown = (event: ReactPointerEvent<HTMLElement>) => {
    if (!enabled || event.button !== 0) return;
    const point = toPoint(event);
    if (!point) return;

    event.preventDefault();
    try {
      event.currentTarget.setPointerCapture(event.pointerId);
    } catch {}
    paintDraft({ start: point, current: point });
  };

  const handlePointerMove = (event: ReactPointerEvent<HTMLElement>) => {
    if (!draftRef.current) return;
    const point = toPoint(event);
    if (!point) return;
    paintDraft({ ...draftRef.current, current: point });
  };

  const finish = (event: ReactPointerEvent<HTMLElement>, commit: boolean) => {
    const active = draftRef.current;
    if (!active) return;

    draftRef.current = null;
    setDraft(null);

    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }

    if (!commit) return;

    const box = toBox(active);
    if (box.width < MIN_REDACTION_BOX_SIZE || box.height < MIN_REDACTION_BOX_SIZE) return;
    onDraw(box);
  };

  return {
    draft,
    handlePointerDown,
    handlePointerMove,
    handlePointerUp: (event: ReactPointerEvent<HTMLElement>) => finish(event, true),
    handlePointerCancel: (event: ReactPointerEvent<HTMLElement>) => finish(event, false),
  };
}
