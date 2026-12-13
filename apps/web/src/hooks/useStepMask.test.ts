// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, test, vi } from "vitest";

const { applyRedactions } = vi.hoisted(() => ({
  applyRedactions: vi.fn(),
}));

vi.mock("./useApplyRedactions", () => ({
  useApplyRedactions: () => ({ applyRedactions, isApplying: false }),
}));

import { useStepMask } from "./useStepMask";

const box = { x: 0.1, y: 0.1, width: 0.2, height: 0.2 };

describe("useStepMask", () => {
  beforeEach(() => {
    applyRedactions.mockReset();
  });

  test("defaults the mask mode to blur and resets it when reopening", () => {
    const { result } = renderHook(() => useStepMask("guide-1", "media-1"));

    expect(result.current.mode).toBe("blur");

    act(() => result.current.handleModeChange("solid"));
    expect(result.current.mode).toBe("solid");

    act(() => result.current.handleOpenChange(true));
    expect(result.current.mode).toBe("blur");
  });

  test("keeps each box's mask mode when more boxes are added", () => {
    const { result } = renderHook(() => useStepMask("guide-1", "media-1"));

    act(() => result.current.addBox({ ...box, mode: "solid" }));
    act(() => result.current.addBox({ x: 0.5, y: 0.5, width: 0.2, height: 0.2, mode: "blur" }));

    expect(result.current.boxes.map((item) => item.mode)).toEqual(["solid", "blur"]);
  });

  test("applies the boxes with their per-box modes", async () => {
    applyRedactions.mockResolvedValue({
      mediaAsset: { url: "https://example.test/redacted.webp" },
    });
    const { result } = renderHook(() => useStepMask("guide-1", "media-1"));

    act(() => result.current.addBox({ ...box, mode: "solid" }));
    await act(async () => {
      await result.current.apply();
    });

    expect(applyRedactions).toHaveBeenCalledWith("media-1", {
      boxes: [{ ...box, mode: "solid" }],
    });
    expect(result.current.boxes).toEqual([]);
    expect(result.current.previewUrl).toBe("https://example.test/redacted.webp");
  });
});
