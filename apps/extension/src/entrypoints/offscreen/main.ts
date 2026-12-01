import { browser } from "wxt/browser";

import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";
import type { StreamCommandResponse } from "@/models";
import { createTabStream } from "@/offscreen/tab-stream";
import { isMessageOfType } from "@/utils/message";

const stream = createTabStream();

browser.runtime.onMessage.addListener((message: unknown): Promise<unknown> | undefined => {
  if (isMessageOfType(message, RUNTIME_MESSAGE_TYPES.OFFSCREEN_START_STREAM)) {
    const streamId =
      typeof message === "object" && message !== null && "streamId" in message
        ? message.streamId
        : undefined;

    if (typeof streamId !== "string" || streamId.length === 0) {
      return Promise.resolve({ ok: false } as StreamCommandResponse);
    }

    return stream.start(streamId).then(
      () => ({ ok: true }) as StreamCommandResponse,
      () => ({ ok: false }) as StreamCommandResponse,
    );
  }

  if (isMessageOfType(message, RUNTIME_MESSAGE_TYPES.OFFSCREEN_GRAB_FRAME)) {
    return stream.grab();
  }

  if (isMessageOfType(message, RUNTIME_MESSAGE_TYPES.OFFSCREEN_STOP_STREAM)) {
    stream.stop();
    return Promise.resolve({ ok: true } as StreamCommandResponse);
  }

  return undefined;
});
