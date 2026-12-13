import { type PointerEvent as ReactPointerEvent, useEffect, useRef, useState } from "react";

const MIN_SCALE = 1;
const MAX_SCALE = 5;
const BUTTON_ZOOM_FACTOR = 1.25;
const WHEEL_ZOOM_SPEED = 0.0015;
const WHEEL_LINE_HEIGHT = 16;
const SPACE_KEY_CODE = "Space";

type Point = { x: number; y: number };
type ZoomTransform = { scale: number; x: number; y: number };
type PanState = {
  pointerId: number;
  startX: number;
  startY: number;
  originX: number;
  originY: number;
  baseX: number;
  baseY: number;
  width: number;
  height: number;
  viewportWidth: number;
  viewportHeight: number;
};

const IDENTITY: ZoomTransform = { scale: 1, x: 0, y: 0 };

const clampScale = (value: number) => Math.min(MAX_SCALE, Math.max(MIN_SCALE, value));

const centerOf = (element: HTMLElement): Point => ({
  x: element.clientWidth / 2,
  y: element.clientHeight / 2,
});

const normalizeWheelDelta = (event: WheelEvent, viewport: HTMLElement) => {
  if (event.deltaMode === WheelEvent.DOM_DELTA_LINE) return event.deltaY * WHEEL_LINE_HEIGHT;
  if (event.deltaMode === WheelEvent.DOM_DELTA_PAGE) return event.deltaY * viewport.clientHeight;
  return event.deltaY;
};

const isEditableTarget = (target: EventTarget | null) =>
  target instanceof HTMLElement &&
  (target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName));

const clampAxis = (value: number, base: number, size: number, viewportSize: number) => {
  const alignsToStart = size <= viewportSize;
  const min = alignsToStart ? -base : viewportSize - size - base;
  const max = alignsToStart ? viewportSize - size - base : -base;
  return Math.min(max, Math.max(min, value));
};

function zoomAround(
  viewport: HTMLElement,
  content: HTMLElement,
  current: ZoomTransform,
  requestedScale: number,
  focal: Point,
): ZoomTransform {
  const scale = clampScale(requestedScale);
  if (scale === current.scale) return current;
  if (scale === MIN_SCALE) return IDENTITY;

  const viewportRect = viewport.getBoundingClientRect();
  const contentRect = content.getBoundingClientRect();
  const baseX = contentRect.left - viewportRect.left - current.x;
  const baseY = contentRect.top - viewportRect.top - current.y;
  const localX = (focal.x - current.x - baseX) / current.scale;
  const localY = (focal.y - current.y - baseY) / current.scale;

  return {
    scale,
    x: focal.x - localX * scale - baseX,
    y: focal.y - localY * scale - baseY,
  };
}

export function useMaskZoom() {
  const [viewport, setViewport] = useState<HTMLDivElement | null>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  const [transform, setTransform] = useState<ZoomTransform>(IDENTITY);
  const transformRef = useRef(transform);
  const [isSpaceHeld, setIsSpaceHeld] = useState(false);
  const [isPanning, setIsPanning] = useState(false);
  const panRef = useRef<PanState | null>(null);

  const apply = (next: ZoomTransform) => {
    transformRef.current = next;
    setTransform(next);
  };

  const zoomTo = (requestedScale: number, focal?: Point) => {
    const content = contentRef.current;
    if (!viewport || !content) return;

    apply(
      zoomAround(
        viewport,
        content,
        transformRef.current,
        requestedScale,
        focal ?? centerOf(viewport),
      ),
    );
  };

  useEffect(() => {
    if (!viewport) return;

    const handleWheel = (event: WheelEvent) => {
      const content = contentRef.current;
      if (!content) return;

      event.preventDefault();

      const rect = viewport.getBoundingClientRect();
      const delta = normalizeWheelDelta(event, viewport);
      const next = zoomAround(
        viewport,
        content,
        transformRef.current,
        transformRef.current.scale * Math.exp(-delta * WHEEL_ZOOM_SPEED),
        { x: event.clientX - rect.left, y: event.clientY - rect.top },
      );

      transformRef.current = next;
      setTransform(next);
    };

    viewport.addEventListener("wheel", handleWheel, { passive: false });
    return () => viewport.removeEventListener("wheel", handleWheel);
  }, [viewport]);

  useEffect(() => {
    if (!viewport) return;

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.code !== SPACE_KEY_CODE || isEditableTarget(event.target)) return;
      event.preventDefault();
      if (!event.repeat) setIsSpaceHeld(true);
    };

    const handleKeyUp = (event: KeyboardEvent) => {
      if (event.code !== SPACE_KEY_CODE) return;
      setIsSpaceHeld(false);
    };

    const handleBlur = () => setIsSpaceHeld(false);

    window.addEventListener("keydown", handleKeyDown);
    window.addEventListener("keyup", handleKeyUp);
    window.addEventListener("blur", handleBlur);

    return () => {
      window.removeEventListener("keydown", handleKeyDown);
      window.removeEventListener("keyup", handleKeyUp);
      window.removeEventListener("blur", handleBlur);
    };
  }, [viewport]);

  const canPan = isSpaceHeld && transform.scale > MIN_SCALE;

  const handlePanPointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (!isSpaceHeld || transformRef.current.scale <= MIN_SCALE || event.button !== 0) return;

    const content = contentRef.current;
    if (!viewport || !content) return;

    event.preventDefault();

    const rect = viewport.getBoundingClientRect();
    const contentRect = content.getBoundingClientRect();

    try {
      event.currentTarget.setPointerCapture(event.pointerId);
    } catch {}

    panRef.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      originX: transformRef.current.x,
      originY: transformRef.current.y,
      baseX: contentRect.left - rect.left - transformRef.current.x,
      baseY: contentRect.top - rect.top - transformRef.current.y,
      width: contentRect.width,
      height: contentRect.height,
      viewportWidth: rect.width,
      viewportHeight: rect.height,
    };
    setIsPanning(true);
  };

  const handlePanPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    const pan = panRef.current;
    if (!pan || pan.pointerId !== event.pointerId) return;

    event.preventDefault();
    apply({
      ...transformRef.current,
      x: clampAxis(
        pan.originX + event.clientX - pan.startX,
        pan.baseX,
        pan.width,
        pan.viewportWidth,
      ),
      y: clampAxis(
        pan.originY + event.clientY - pan.startY,
        pan.baseY,
        pan.height,
        pan.viewportHeight,
      ),
    });
  };

  const finishPan = (event: ReactPointerEvent<HTMLDivElement>) => {
    const pan = panRef.current;
    if (!pan || pan.pointerId !== event.pointerId) return;

    panRef.current = null;
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
    setIsPanning(false);
  };

  const reset = () => {
    panRef.current = null;
    setIsPanning(false);
    setIsSpaceHeld(false);
    apply(IDENTITY);
  };

  return {
    viewportRef: setViewport,
    contentRef,
    scale: transform.scale,
    canZoomIn: transform.scale < MAX_SCALE,
    canZoomOut: transform.scale > MIN_SCALE,
    transformStyle: `translate(${transform.x}px, ${transform.y}px) scale(${transform.scale})`,
    zoomIn: () => zoomTo(transformRef.current.scale * BUTTON_ZOOM_FACTOR),
    zoomOut: () => zoomTo(transformRef.current.scale / BUTTON_ZOOM_FACTOR),
    reset,
    isSpaceHeld,
    isPanning,
    canPan,
    panPointerHandlers: {
      onPointerDown: handlePanPointerDown,
      onPointerMove: handlePanPointerMove,
      onPointerUp: finishPan,
      onPointerCancel: finishPan,
    },
  };
}
