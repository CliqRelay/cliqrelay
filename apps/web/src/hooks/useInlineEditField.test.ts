// @vitest-environment jsdom
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, test, vi } from "vitest";

const { toast } = vi.hoisted(() => ({
  toast: { error: vi.fn() },
}));

vi.mock("@/lib/toast", () => ({ toast }));

import { useInlineEditField, type InlineEditSaveResult } from "./useInlineEditField";

function renderField(onSave: (value: string) => InlineEditSaveResult) {
  const harness = renderHook(() => useInlineEditField("Old value", false, onSave));
  act(() => {
    harness.result.current.startEditing();
    harness.result.current.handleChange("New value");
    harness.result.current.save();
  });
  return harness;
}

describe("useInlineEditField save failures", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  test("rolls back and toasts when the save rejects", async () => {
    const onSave = vi.fn().mockRejectedValue(new Error("Network down"));
    const { result } = renderField(onSave);

    expect(onSave).toHaveBeenCalledWith("New value");
    expect(result.current.localValue).toBe("New value");

    await waitFor(() => expect(result.current.localValue).toBe("Old value"));
    expect(toast.error).toHaveBeenCalledWith("Error", { description: "Network down" });
  });

  test("rolls back and toasts when the save throws synchronously", () => {
    const onSave = vi.fn().mockImplementation(() => {
      throw new Error("Boom");
    });
    const { result } = renderField(onSave);

    expect(result.current.localValue).toBe("Old value");
    expect(toast.error).toHaveBeenCalledWith("Error", { description: "Boom" });
  });

  test("rolls back without toasting when the save resolves false", async () => {
    const onSave = vi.fn().mockResolvedValue(false);
    const { result } = renderField(onSave);

    await waitFor(() => expect(result.current.localValue).toBe("Old value"));
    expect(toast.error).not.toHaveBeenCalled();
  });

  test("keeps the new value while the save is pending and editing stops", async () => {
    let resolveSave: (saved: boolean) => void = () => {};
    const onSave = vi.fn().mockImplementation(
      () =>
        new Promise<boolean>((resolve) => {
          resolveSave = resolve;
        }),
    );
    const harness = renderHook(
      ({ externalValue, isEditing }: { externalValue: string; isEditing: boolean }) =>
        useInlineEditField(externalValue, isEditing, onSave),
      { initialProps: { externalValue: "Old value", isEditing: false } },
    );

    harness.rerender({ externalValue: "Old value", isEditing: true });
    act(() => {
      harness.result.current.startEditing();
      harness.result.current.handleChange("New value");
      harness.result.current.save();
    });
    harness.rerender({ externalValue: "Old value", isEditing: false });

    expect(harness.result.current.localValue).toBe("New value");

    harness.rerender({ externalValue: "New value", isEditing: false });
    await act(async () => {
      resolveSave(true);
    });
    expect(harness.result.current.localValue).toBe("New value");

    harness.rerender({ externalValue: "Server value", isEditing: false });
    expect(harness.result.current.localValue).toBe("Server value");
    expect(toast.error).not.toHaveBeenCalled();
  });

  test("rolls back after editing stops when the pending save resolves false", async () => {
    let resolveSave: (saved: boolean) => void = () => {};
    const onSave = vi.fn().mockImplementation(
      () =>
        new Promise<boolean>((resolve) => {
          resolveSave = resolve;
        }),
    );
    const harness = renderHook(
      ({ externalValue, isEditing }: { externalValue: string; isEditing: boolean }) =>
        useInlineEditField(externalValue, isEditing, onSave),
      { initialProps: { externalValue: "Old value", isEditing: false } },
    );

    harness.rerender({ externalValue: "Old value", isEditing: true });
    act(() => {
      harness.result.current.startEditing();
      harness.result.current.handleChange("New value");
      harness.result.current.save();
    });
    harness.rerender({ externalValue: "Old value", isEditing: false });
    expect(harness.result.current.localValue).toBe("New value");

    await act(async () => {
      resolveSave(false);
    });
    await waitFor(() => expect(harness.result.current.localValue).toBe("Old value"));
    expect(toast.error).not.toHaveBeenCalled();
  });

  test("rolls back when the save returns a thenable that resolves false", async () => {
    const thenable = {
      // oxlint-disable-next-line unicorn/no-thenable -- fake thenable for the save-result guard
      then: (onFulfilled: (value: boolean) => void) => {
        onFulfilled(false);
      },
    } as unknown as Promise<boolean>;
    const onSave = vi.fn().mockReturnValue(thenable);
    const { result } = renderField(onSave);

    await waitFor(() => expect(result.current.localValue).toBe("Old value"));
    expect(toast.error).not.toHaveBeenCalled();
  });
});
