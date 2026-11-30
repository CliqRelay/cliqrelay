import { describe, expect, test, vi } from "vitest";

import { createScreenshotEnrichmentQueue } from "./screenshot-enrichment.service";

const blobs = {
  screenshotBlob: new Blob(["screenshot"]),
  thumbnailBlob: new Blob(["thumbnail"]),
  width: 100,
  height: 50,
};

const createDeferred = <T>() => {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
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

  test("queues a burst larger than the old cap instead of dropping it", async () => {
    const gates: Array<ReturnType<typeof createDeferred<typeof blobs>>> = [];
    const processScreenshot = vi.fn().mockImplementation(() => {
      const gate = createDeferred<typeof blobs>();
      gates.push(gate);
      return gate.promise;
    });
    const markUnavailable = vi.fn().mockResolvedValue(undefined);
    const queue = createQueue({ processScreenshot, markUnavailable, maxSize: 1 });

    const first = queue.enqueue({ stepIds: ["step-1"], dataUrl: "data:one" });
    const second = queue.enqueue({ stepIds: ["step-2"], dataUrl: "data:two" });
    const third = queue.enqueue({ stepIds: ["step-3"], dataUrl: "data:three" });

    await vi.waitFor(() => expect(gates).toHaveLength(1));
    expect(queue.size()).toBe(1);

    gates[0]?.resolve(blobs);
    await first;
    await vi.waitFor(() => expect(gates).toHaveLength(2));

    gates[1]?.resolve(blobs);
    await second;
    await vi.waitFor(() => expect(gates).toHaveLength(3));

    gates[2]?.resolve(blobs);
    await third;

    expect(processScreenshot).toHaveBeenCalledTimes(3);
    expect(markUnavailable).not.toHaveBeenCalled();
  });

  test("keeps a valid frame when encoding takes longer than the old timeout", async () => {
    vi.useFakeTimers();
    const gate = createDeferred<typeof blobs>();
    const attachBlobs = vi.fn().mockResolvedValue(undefined);
    const markUnavailable = vi.fn().mockResolvedValue(undefined);
    const queue = createQueue({
      processScreenshot: vi.fn().mockReturnValue(gate.promise),
      attachBlobs,
      markUnavailable,
    });

    try {
      const task = queue.enqueue({ stepIds: ["nav-1"], dataUrl: "data:one" });

      await vi.advanceTimersByTimeAsync(10_000);
      expect(markUnavailable).not.toHaveBeenCalled();

      gate.resolve(blobs);
      await task;

      expect(attachBlobs).toHaveBeenCalledWith(["nav-1"], blobs);
      expect(markUnavailable).not.toHaveBeenCalled();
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
