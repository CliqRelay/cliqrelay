import { describe, expect, test, vi } from "vitest";

import { createScreenshotEnrichmentQueue } from "./screenshot-enrichment.service";

const blobs = {
  screenshotBlob: new Blob(["screenshot"]),
  thumbnailBlob: new Blob(["thumbnail"]),
  width: 100,
  height: 50,
};

const createQueue = (
  overrides: Partial<Parameters<typeof createScreenshotEnrichmentQueue>[0]> = {},
) =>
  createScreenshotEnrichmentQueue({
    processScreenshot: vi.fn().mockResolvedValue(blobs),
    attachBlobs: vi.fn().mockResolvedValue(undefined),
    markUnavailable: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  });

describe("screenshot enrichment queue", () => {
  test("processes one task at a time and attaches the blobs", async () => {
    const processScreenshot = vi.fn().mockResolvedValue(blobs);
    const attachBlobs = vi.fn().mockResolvedValue(undefined);
    const queue = createQueue({ processScreenshot, attachBlobs });

    await queue.enqueue({ stepIds: ["nav-1", "click-1"], dataUrl: "data:one" });

    expect(processScreenshot).toHaveBeenCalledWith("data:one");
    expect(attachBlobs).toHaveBeenCalledWith(["nav-1", "click-1"], blobs);
  });

  test("marks the rows unavailable when enrichment fails", async () => {
    const markUnavailable = vi.fn().mockResolvedValue(undefined);
    const queue = createQueue({
      processScreenshot: vi.fn().mockRejectedValue(new Error("decode failed")),
      markUnavailable,
    });

    await queue.enqueue({ stepIds: ["nav-1"], dataUrl: "data:one" });

    expect(markUnavailable).toHaveBeenCalledWith(["nav-1"]);
  });

  test("starts the timeout when the task runs, not when it is queued", async () => {
    vi.useFakeTimers();
    const markUnavailable = vi.fn().mockResolvedValue(undefined);
    const queue = createQueue({
      processScreenshot: vi.fn().mockReturnValue(new Promise(() => {})),
      markUnavailable,
      timeoutMs: 1000,
    });

    try {
      const first = queue.enqueue({ stepIds: ["nav-1"], dataUrl: "data:one" });
      const second = queue.enqueue({ stepIds: ["nav-2"], dataUrl: "data:two" });

      await vi.advanceTimersByTimeAsync(1000);
      expect(markUnavailable).toHaveBeenCalledWith(["nav-1"]);
      await first;

      await vi.advanceTimersByTimeAsync(999);
      expect(markUnavailable).not.toHaveBeenCalledWith(["nav-2"]);

      await vi.advanceTimersByTimeAsync(1);
      expect(markUnavailable).toHaveBeenCalledWith(["nav-2"]);
      await second;
    } finally {
      vi.useRealTimers();
    }
  });

  test("marks new rows unavailable instead of rejecting a full queue", async () => {
    vi.useFakeTimers();
    const markUnavailable = vi.fn().mockResolvedValue(undefined);
    const queue = createQueue({
      processScreenshot: vi.fn().mockReturnValue(new Promise(() => {})),
      markUnavailable,
      maxSize: 1,
      timeoutMs: 10_000,
    });

    try {
      void queue.enqueue({ stepIds: ["nav-1"], dataUrl: "data:one" });
      const queued = queue.enqueue({ stepIds: ["nav-2"], dataUrl: "data:two" });

      await expect(queue.enqueue({ stepIds: ["nav-3"], dataUrl: "data:three" })).resolves.toBe(
        undefined,
      );
      expect(markUnavailable).toHaveBeenCalledWith(["nav-3"]);
      expect(queue.size()).toBe(1);

      void queued;
    } finally {
      vi.useRealTimers();
    }
  });

  test("resolves immediately when there is nothing to enrich", async () => {
    const processScreenshot = vi.fn();
    const queue = createQueue({ processScreenshot });

    await expect(queue.enqueue({ stepIds: [], dataUrl: "data:one" })).resolves.toBeUndefined();
    expect(processScreenshot).not.toHaveBeenCalled();
    expect(queue.size()).toBe(0);
  });
});
