import { useEffect, useRef, useState } from "react";

const MIN_SCALE = 1;
const MAX_SCALE = 5;
const BUTTON_ZOOM_FACTOR = 1.25;
const WHEEL_ZOOM_SPEED = 0.0015;
const WHEEL_LINE_HEIGHT = 16;

type Point = { x: number; y: number };
type ZoomTransform = { scale: number; x: number; y: number };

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

  return {
    viewportRef: setViewport,
    contentRef,
    scale: transform.scale,
    canZoomIn: transform.scale < MAX_SCALE,
    canZoomOut: transform.scale > MIN_SCALE,
    transformStyle: `translate(${transform.x}px, ${transform.y}px) scale(${transform.scale})`,
    zoomIn: () => zoomTo(transformRef.current.scale * BUTTON_ZOOM_FACTOR),
    zoomOut: () => zoomTo(transformRef.current.scale / BUTTON_ZOOM_FACTOR),
    reset: () => apply(IDENTITY),
  };
}
