import { THUMBNAIL_QUALITY, THUMBNAIL_WIDTH, WEBP_QUALITY } from "./constants";
import type { MaskConfig, ProcessScreenshotOptions, ProcessedScreenshot } from "@/models";

export const dataUrlToBlob = (dataUrl: string): Blob => {
  const [header = "", data = ""] = dataUrl.split(",");
  const mimeType = header.match(/:(.*?);/)?.[1] ?? "image/png";
  const byteString = atob(data);
  const bytes = new Uint8Array(byteString.length);
  for (let i = 0; i < byteString.length; i++) {
    bytes[i] = byteString.charCodeAt(i);
  }
  return new Blob([bytes], { type: mimeType });
};

const BASE64_CHUNK_SIZE = 0x8000;

/**
 * Worker-safe base64. FileReader exists in modern workers but is slower and is
 * not guaranteed on the Chrome 114 floor, so encode the bytes directly.
 */
export const blobToBase64 = async (blob: Blob): Promise<string> => {
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let binary = "";
  for (let i = 0; i < bytes.length; i += BASE64_CHUNK_SIZE) {
    binary += String.fromCharCode(...bytes.subarray(i, i + BASE64_CHUNK_SIZE));
  }
  return btoa(binary);
};

export const blobToDataUrl = async (blob: Blob): Promise<string> =>
  `data:${blob.type || "application/octet-stream"};base64,${await blobToBase64(blob)}`;

type EncodingOptions = {
  quality?: number;
  thumbnailWidth?: number;
  thumbnailQuality?: number;
};

const drawMasks = (
  ctx: OffscreenCanvasRenderingContext2D,
  canvas: OffscreenCanvas,
  mask: MaskConfig,
) => {
  if (mask.boxes.length === 0) {
    return;
  }

  const { width, height } = canvas;
  const source = new OffscreenCanvas(width, height);
  const sourceContext = source.getContext("2d");
  if (!sourceContext) {
    return;
  }
  sourceContext.drawImage(canvas, 0, 0);

  for (const box of mask.boxes) {
    const x = Math.round(box.x * width);
    const y = Math.round(box.y * height);
    const w = Math.round(box.width * width);
    const h = Math.round(box.height * height);
    if (w <= 0 || h <= 0) {
      continue;
    }

    if (mask.mode === "solid") {
      ctx.fillStyle = "#000000";
      ctx.fillRect(x, y, w, h);
      continue;
    }

    const block = Math.max(2, Math.floor(Math.min(w, h) / 8));
    const small = new OffscreenCanvas(
      Math.max(1, Math.floor(w / block)),
      Math.max(1, Math.floor(h / block)),
    );
    const smallContext = small.getContext("2d");
    if (!smallContext) {
      continue;
    }
    smallContext.drawImage(source, x, y, w, h, 0, 0, small.width, small.height);

    ctx.save();
    ctx.beginPath();
    ctx.rect(x, y, w, h);
    ctx.clip();
    ctx.filter = `blur(${Math.max(4, Math.min(w, h) * 0.15)}px)`;
    ctx.imageSmoothingEnabled = true;
    ctx.drawImage(small, 0, 0, small.width, small.height, x, y, w, h);
    ctx.restore();
  }
};

export const processScreenshot = async (
  dataUrl: string,
  {
    quality = WEBP_QUALITY,
    thumbnailWidth = THUMBNAIL_WIDTH,
    thumbnailQuality = THUMBNAIL_QUALITY,
    mask,
  }: EncodingOptions & ProcessScreenshotOptions = {},
): Promise<ProcessedScreenshot> => {
  const bitmap = await createImageBitmap(dataUrlToBlob(dataUrl));
  const { width, height } = bitmap;

  try {
    const screenshotCanvas = new OffscreenCanvas(width, height);
    const screenshotContext = screenshotCanvas.getContext("2d");
    if (!screenshotContext) {
      throw new Error("OffscreenCanvas 2D context is unavailable");
    }
    screenshotContext.drawImage(bitmap, 0, 0);
    if (mask) {
      drawMasks(screenshotContext, screenshotCanvas, mask);
    }
    const screenshotBlob = await screenshotCanvas.convertToBlob({
      type: "image/webp",
      quality,
    });

    const thumbnailHeight = Math.max(1, Math.round((thumbnailWidth * height) / width));
    const thumbnailCanvas = new OffscreenCanvas(thumbnailWidth, thumbnailHeight);
    const thumbnailContext = thumbnailCanvas.getContext("2d");
    if (!thumbnailContext) {
      throw new Error("OffscreenCanvas 2D context is unavailable");
    }
    thumbnailContext.drawImage(screenshotCanvas, 0, 0, thumbnailWidth, thumbnailHeight);
    const thumbnailBlob = await thumbnailCanvas.convertToBlob({
      type: "image/webp",
      quality: thumbnailQuality,
    });

    return { screenshotBlob, thumbnailBlob, width, height };
  } finally {
    bitmap.close();
  }
};
