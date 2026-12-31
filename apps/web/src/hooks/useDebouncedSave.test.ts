// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import {
  cancelStepDebouncedSave,
  flushStepDebouncedSave,
  useDebouncedSave,
} from "./useDebouncedSave";

describe("useDebouncedSave", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  test("saves after the debounce delay", () => {
    const onSave = vi.fn();
    const { result } = renderHook(() => useDebouncedSave("step-1", onSave));

    act(() => {
      result.current("actionText", "First");
    });
    expect(onSave).not.toHaveBeenCalled();

    act(() => {
      vi.advanceTimersByTime(600);
    });
    expect(onSave).toHaveBeenCalledWith("step-1", { actionText: "First" });
  });

  test("flushStepDebouncedSave saves immediately with the latest value", () => {
    const onSave = vi.fn();
    const { result } = renderHook(() => useDebouncedSave("step-1", onSave));

    act(() => {
      result.current("actionText", "First");
      result.current("actionText", "Updated");
    });

    act(() => {
      flushStepDebouncedSave("step-1");
    });
    expect(onSave).toHaveBeenCalledTimes(1);
    expect(onSave).toHaveBeenCalledWith("step-1", { actionText: "Updated" });
  });

  test("unmount cancels a pending save", () => {
    const onSave = vi.fn();
    const { result, unmount } = renderHook(() => useDebouncedSave("step-1", onSave));

    act(() => {
      result.current("actionText", "First");
    });
    unmount();

    act(() => {
      vi.advanceTimersByTime(600);
    });
    expect(onSave).not.toHaveBeenCalled();
  });

  test("cancelStepDebouncedSave suppresses a pending save", () => {
    const onSave = vi.fn();
    const { result } = renderHook(() => useDebouncedSave("step-1", onSave));

    act(() => {
      result.current("actionText", "First");
    });

    act(() => {
      cancelStepDebouncedSave("step-1");
    });

    act(() => {
      vi.advanceTimersByTime(600);
    });
    expect(onSave).not.toHaveBeenCalled();
  });
});
