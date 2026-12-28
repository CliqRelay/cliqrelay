// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { useDebouncedValue } from "./useDebouncedValue";

describe("useDebouncedValue", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  test("returns the initial value immediately", () => {
    const { result } = renderHook(() => useDebouncedValue("react", 300));

    expect(result.current).toBe("react");
  });

  test("updates only after the delay has passed without changes", () => {
    let value = "r";
    const { result, rerender } = renderHook(() => useDebouncedValue(value, 300));

    value = "react.dev";
    rerender();

    act(() => {
      vi.advanceTimersByTime(299);
    });
    expect(result.current).toBe("r");

    act(() => {
      vi.advanceTimersByTime(1);
    });
    expect(result.current).toBe("react.dev");
  });

  test("resets the timer on every change so rapid keystrokes coalesce", () => {
    let value = "";
    const { result, rerender } = renderHook(() => useDebouncedValue(value, 300));

    for (const next of ["r", "re", "rea"]) {
      value = next;
      rerender();
      act(() => {
        vi.advanceTimersByTime(200);
      });
      expect(result.current).toBe("");
    }

    act(() => {
      vi.advanceTimersByTime(100);
    });
    expect(result.current).toBe("rea");
  });
});
