import { afterEach, describe, expect, test, vi } from "vitest";

import { createTabStream } from "./tab-stream";
import type { TabStream } from "./tab-stream";

let stream: TabStream | undefined;
let canvasStream: MediaStream | undefined;

const createCanvasStream = () => {
  const canvas = document.createElement("canvas");
  canvas.width = 64;
  canvas.height = 32;
  const context = canvas.getContext("2d");
  if (!context) {
    throw new Error("Canvas 2D is unavailable");
  }
  context.fillStyle = "rgb(255, 0, 0)";
  context.fillRect(0, 0, canvas.width, canvas.height);
  canvasStream = canvas.captureStream(30);
  return canvasStream;
};

afterEach(() => {
  stream?.stop();
  stream = undefined;
  for (const track of canvasStream?.getTracks() ?? []) {
    track.stop();
  }
  canvasStream = undefined;
});

describe("tab stream", () => {
  test("grabs the current video frame with its dimensions", async () => {
    const media = createCanvasStream();
    stream = createTabStream({
      getUserMedia: async () => media,
      now: () => 1234,
    });

    await stream.start("stream-1");
    const frame = await vi.waitFor(async () => {
      const grabbed = await stream?.grab();
      expect(grabbed).not.toBeNull();
      return grabbed;
    });

    expect(frame?.width).toBe(64);
    expect(frame?.height).toBe(32);
    expect(frame?.capturedAt).toBe(1234);
    expect(frame?.dataUrl.startsWith("data:image/")).toBe(true);
  });

  test("writes the frame content to the data URL", async () => {
    const media = createCanvasStream();
    stream = createTabStream({ getUserMedia: async () => media });

    await stream.start("stream-1");
    const frame = await vi.waitFor(async () => {
      const grabbed = await stream?.grab();
      expect(grabbed).not.toBeNull();
      return grabbed;
    });

    const image = new Image();
    image.src = frame?.dataUrl ?? "";
    await image.decode();

    const output = document.createElement("canvas");
    output.width = image.width;
    output.height = image.height;
    const context = output.getContext("2d");
    context?.drawImage(image, 0, 0);
    const [red, green, blue] = context?.getImageData(1, 1, 1, 1).data ?? [];

    expect(red).toBeGreaterThan(200);
    expect(green).toBeLessThan(60);
    expect(blue).toBeLessThan(60);
  });

  test("stop releases the media tracks", async () => {
    const media = createCanvasStream();
    stream = createTabStream({ getUserMedia: async () => media });

    await stream.start("stream-1");
    expect(stream.isActive()).toBe(true);

    stream.stop();

    expect(stream.isActive()).toBe(false);
    expect(media.getTracks().every((track) => track.readyState === "ended")).toBe(true);
    await expect(stream.grab()).resolves.toBeNull();
  });
});
