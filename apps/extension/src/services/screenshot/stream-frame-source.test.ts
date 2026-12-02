import { describe, expect, test, vi } from "vitest";

import { createStreamFrameSource } from "./stream-frame-source";
import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";

const frame = {
  dataUrl: "data:image/webp;base64,frame",
  width: 1280,
  height: 720,
  capturedAt: 1000,
};

const setup = (active = true, ownerTabId: number | null = 1) => {
  const sendMessage = vi.fn().mockResolvedValue(frame);
  const log = vi.fn();
  const source = createStreamFrameSource({
    sendMessage,
    isActive: () => active,
    getTabId: () => ownerTabId ?? undefined,
    log,
  });
  return { source, sendMessage, log };
};

describe("stream frame source", () => {
  test("grabs a frame from the offscreen document for the owned tab", async () => {
    const { source, sendMessage } = setup();

    await expect(source.captureInteraction(1, "2026-11-30T10:00:00.000Z")).resolves.toEqual({
      dataUrl: frame.dataUrl,
      capturedAt: frame.capturedAt,
    });
    expect(sendMessage).toHaveBeenCalledWith({
      type: RUNTIME_MESSAGE_TYPES.OFFSCREEN_GRAB_FRAME,
    });
  });

  test("returns null for a different tab without grabbing a frame", async () => {
    const { source, sendMessage } = setup(true, 1);

    await expect(source.captureInteraction(2, "2026-11-30T10:00:00.000Z")).resolves.toBeNull();
    expect(sendMessage).not.toHaveBeenCalled();
  });

  test("keeps the legacy grab when the stream owner is unknown", async () => {
    const { source, sendMessage } = setup(true, null);

    await expect(source.captureInteraction(1, "2026-11-30T10:00:00.000Z")).resolves.toEqual({
      dataUrl: frame.dataUrl,
      capturedAt: frame.capturedAt,
    });
    expect(sendMessage).toHaveBeenCalledWith({
      type: RUNTIME_MESSAGE_TYPES.OFFSCREEN_GRAB_FRAME,
    });
  });

  test("grabs even when the in-memory active flag is stale", async () => {
    const { source, sendMessage } = setup(false);

    await expect(source.captureInteraction(1, "2026-11-30T10:00:00.000Z")).resolves.toEqual({
      dataUrl: frame.dataUrl,
      capturedAt: frame.capturedAt,
    });
    expect(sendMessage).toHaveBeenCalledWith({
      type: RUNTIME_MESSAGE_TYPES.OFFSCREEN_GRAB_FRAME,
    });
  });

  test("returns null when the offscreen document is missing", async () => {
    const { source, sendMessage } = setup();
    sendMessage.mockRejectedValue(new Error("Could not establish connection"));

    await expect(source.captureInteraction(1, "2026-11-30T10:00:00.000Z")).resolves.toBeNull();
  });

  test("returns null when the offscreen grab fails", async () => {
    const { source, sendMessage } = setup();
    sendMessage.mockResolvedValue(null);

    await expect(source.captureInteraction(1, "2026-11-30T10:00:00.000Z")).resolves.toBeNull();
  });

  test("rejects a response that fails Zod validation", async () => {
    const { source, sendMessage, log } = setup();
    sendMessage.mockResolvedValue({ dataUrl: "", width: -1, capturedAt: "soon" });

    await expect(source.captureInteraction(1, "2026-11-30T10:00:00.000Z")).resolves.toBeNull();
    expect(log).toHaveBeenCalledWith(
      "[background] Invalid offscreen frame response:",
      expect.anything(),
    );
  });

  test("reports ownership only for the tab that owns the stream", () => {
    const { source } = setup(true, 1);

    expect(source.isStreamTab(1)).toBe(true);
    expect(source.isStreamTab(2)).toBe(false);
  });

  test("reports no owner when the stream has no tab", () => {
    const { source } = setup(true, null);

    expect(source.isStreamTab(1)).toBe(false);
  });
});
