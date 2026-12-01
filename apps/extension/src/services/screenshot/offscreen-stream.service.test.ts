import { describe, expect, test, vi } from "vitest";

import { createOffscreenStream } from "./offscreen-stream.service";
import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";

const setup = (initiallyOpen = false) => {
  const state = { open: initiallyOpen };
  const offscreen = {
    createDocument: vi.fn(async () => {
      state.open = true;
    }),
    closeDocument: vi.fn(async () => {
      state.open = false;
    }),
  };
  const hasDocument = vi.fn(async () => state.open);
  const sendMessage = vi.fn().mockResolvedValue({ ok: true });
  const log = vi.fn();
  const stream = createOffscreenStream({ offscreen, hasDocument, sendMessage, log });
  return { stream, offscreen, hasDocument, sendMessage, log };
};

describe("offscreen stream", () => {
  test("detects an existing document through the runtime contexts", async () => {
    const { stream, offscreen, hasDocument } = setup(true);

    await stream.start("stream-1");

    expect(hasDocument).toHaveBeenCalled();
    expect(offscreen.createDocument).not.toHaveBeenCalled();
  });

  test("creates one offscreen document and starts the stream", async () => {
    const { stream, offscreen, sendMessage } = setup();

    await expect(stream.start("stream-1")).resolves.toBe(true);

    expect(offscreen.createDocument).toHaveBeenCalledTimes(1);
    expect(offscreen.createDocument).toHaveBeenCalledWith(
      expect.objectContaining({
        url: "offscreen.html",
        reasons: ["USER_MEDIA"],
      }),
    );
    expect(sendMessage).toHaveBeenCalledWith({
      type: RUNTIME_MESSAGE_TYPES.OFFSCREEN_START_STREAM,
      streamId: "stream-1",
    });
    expect(stream.isActive()).toBe(true);
  });

  test("reuses an existing offscreen document", async () => {
    const { stream, offscreen } = setup(true);

    await stream.start("stream-1");

    expect(offscreen.createDocument).not.toHaveBeenCalled();
  });

  test("rehydrates the active flag from an existing document after a worker restart", async () => {
    const { stream } = setup(true);

    await stream.rehydrate();

    expect(stream.isActive()).toBe(true);
  });

  test("clears the active flag when no offscreen document exists at startup", async () => {
    const { stream } = setup(false);

    await stream.rehydrate();

    expect(stream.isActive()).toBe(false);
  });

  test("does not create a second document for the same session", async () => {
    const { stream, offscreen, sendMessage } = setup();

    await stream.start("stream-1");
    await stream.start("stream-1");

    expect(offscreen.createDocument).toHaveBeenCalledTimes(1);
    expect(sendMessage).toHaveBeenCalledTimes(1);
  });

  test("a stop issued during a start closes the stream that just started", async () => {
    const { stream, offscreen } = setup();

    const started = stream.start("stream-1");
    const stopped = stream.stop();

    await expect(started).resolves.toBe(true);
    await stopped;

    expect(offscreen.closeDocument).toHaveBeenCalledTimes(1);
    expect(stream.isActive()).toBe(false);
  });

  test("stops the stream and closes the document", async () => {
    const { stream, offscreen, sendMessage } = setup();

    await stream.start("stream-1");
    await stream.stop();

    expect(sendMessage).toHaveBeenLastCalledWith({
      type: RUNTIME_MESSAGE_TYPES.OFFSCREEN_STOP_STREAM,
    });
    expect(offscreen.closeDocument).toHaveBeenCalledTimes(1);
    expect(stream.isActive()).toBe(false);
  });

  test("keeps the fallback available when startup fails", async () => {
    const { stream, offscreen, sendMessage, log } = setup();
    sendMessage.mockResolvedValue({ ok: false });

    await expect(stream.start("stream-1")).resolves.toBe(false);

    expect(stream.isActive()).toBe(false);
    expect(log).toHaveBeenCalledWith(
      "[background] Failed to start the offscreen tab stream:",
      expect.any(Error),
    );
    expect(offscreen.closeDocument).toHaveBeenCalled();
  });
});
