import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { commands } from "vitest/browser";

import { createCaptureService } from "./capture.service";
import type { CaptureEventPayload } from "@/models";

describe("capture service pointerup click fallback", () => {
  const sink = vi.fn();
  const primeScreenshot = vi.fn();
  let stop: () => void;

  const payloads = (): CaptureEventPayload[] =>
    sink.mock.calls.map(([message]) => message.payload as CaptureEventPayload);

  const clickPayloads = (): CaptureEventPayload[] =>
    payloads().filter((payload) => payload.action === "click");

  const movePointerToCenter = async (element: Element) => {
    const { left, top, width, height } = element.getBoundingClientRect();
    await commands.movePointer(left + width / 2, top + height / 2);
  };

  beforeEach(() => {
    vi.clearAllMocks();
    document.body.innerHTML = "";
    document.body.style.margin = "0";
    const service = createCaptureService({ sink, primeScreenshot });
    stop = service.start(document);
  });

  afterEach(() => {
    stop();
  });

  test("captures a click when the target is removed on pointerup", async () => {
    const item = document.createElement("button");
    item.textContent = "Choice A";
    item.style.width = "120px";
    item.style.height = "40px";
    document.body.append(item);
    item.addEventListener("pointerup", () => {
      item.remove();
    });

    await movePointerToCenter(item);
    await commands.pressPointer();
    await commands.releasePointer();

    await vi.waitFor(() => {
      expect(clickPayloads()).toHaveLength(1);
    });

    const [click] = clickPayloads();
    const captureId = primeScreenshot.mock.calls[0]?.[0] as string | undefined;
    expect(captureId).toEqual(expect.any(String));
    expect(click?.captureId).toBe(captureId);
    expect(click?.targetElement?.innerText).toContain("Choice A");
    expect(click?.targetElement?.boundingBox?.width).toBeGreaterThan(0);
    expect(click?.targetElement?.boundingBox?.height).toBeGreaterThan(0);
    expect(item.isConnected).toBe(false);

    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(clickPayloads()).toHaveLength(1);
  });

  test("does not duplicate a normal click", async () => {
    const button = document.createElement("button");
    button.textContent = "Save";
    button.style.width = "120px";
    button.style.height = "40px";
    document.body.append(button);

    await movePointerToCenter(button);
    await commands.pressPointer();
    await commands.releasePointer();

    await vi.waitFor(() => {
      expect(clickPayloads()).toHaveLength(1);
    });

    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(clickPayloads()).toHaveLength(1);
    expect(clickPayloads()[0]?.captureId).toBe(
      primeScreenshot.mock.calls[0]?.[0] as string | undefined,
    );
    expect(clickPayloads()[0]?.targetElement?.innerText).toContain("Save");
  });
});
