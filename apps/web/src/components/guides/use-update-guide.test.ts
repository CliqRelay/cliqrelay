// @vitest-environment jsdom
import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, test, vi } from "vitest";

const {
  cancelQueries,
  getQueryData,
  invalidateQueries,
  mergeGuideMetadataUpdates,
  setQueryData,
  toast,
  updateGuide,
} = vi.hoisted(() => ({
  cancelQueries: vi.fn(),
  getQueryData: vi.fn(),
  invalidateQueries: vi.fn(),
  mergeGuideMetadataUpdates: vi.fn(
    (
      freshMetadata: Record<string, unknown> | null | undefined,
      updatesMetadata: Record<string, unknown> | null,
    ) => ({ ...freshMetadata, ...updatesMetadata }),
  ),
  setQueryData: vi.fn(),
  toast: { error: vi.fn() },
  updateGuide: vi.fn(),
}));

vi.mock("@tanstack/react-query", () => ({
  useQueryClient: () => ({ cancelQueries, getQueryData, invalidateQueries, setQueryData }),
}));

vi.mock("@repo/api-client", () => ({
  api: {
    guides: {
      getGetGuideByIdQueryKey: (id: string) => [`/api/v1/guides/${id}`],
      getGetAllGuidesQueryKey: () => ["/api/v1/guides"],
      getGetStarredGuidesQueryKey: () => ["/api/v1/guides/starred"],
    },
  },
}));

vi.mock("@/lib/toast", () => ({ toast }));
vi.mock("@/models/guides", () => ({ mergeGuideMetadataUpdates }));
vi.mock("@/server-fns/guides", () => ({ updateGuide }));

import type { Guide } from "@repo/api-client";

import { useUpdateGuide } from "./use-update-guide";

const GUIDE_ID = "guide-1";
const GUIDE_KEY = [`/api/v1/guides/${GUIDE_ID}`];

const previousGuide = {
  id: GUIDE_ID,
  title: "Old title",
  description: "Old description",
  isStarred: true,
  creator: { id: "user-1" },
  metadata: { logo: null },
} as unknown as Guide;

type CachedGuideData = { guide: Guide };

const applyUpdater = (callIndex: number, guide: Guide): Guide => {
  const updater = setQueryData.mock.calls[callIndex][1] as (
    old: CachedGuideData,
  ) => CachedGuideData;
  return updater({ guide }).guide;
};

describe("useUpdateGuide", () => {
  const refetchGuide = vi.fn();

  beforeEach(() => {
    vi.clearAllMocks();
    cancelQueries.mockResolvedValue(undefined);
    getQueryData.mockReturnValue({ guide: previousGuide });
    refetchGuide.mockResolvedValue(previousGuide);
  });

  test("applies the optimistic title before the server responds, then merges the server guide", async () => {
    let resolveUpdate: (guide: Guide) => void = () => {};
    updateGuide.mockImplementation(
      () =>
        new Promise<Guide>((resolve) => {
          resolveUpdate = resolve;
        }),
    );
    const { result } = renderHook(() => useUpdateGuide(GUIDE_ID, refetchGuide));

    const pending = result.current.handleUpdateGuide({ title: "New title" });
    await vi.waitFor(() => expect(setQueryData).toHaveBeenCalledTimes(1));

    expect(cancelQueries).toHaveBeenCalledWith({ queryKey: GUIDE_KEY });
    expect(setQueryData).toHaveBeenCalledWith(GUIDE_KEY, expect.any(Function));
    expect(applyUpdater(0, previousGuide).title).toBe("New title");
    expect(updateGuide).toHaveBeenCalledWith({
      data: { guideId: GUIDE_ID, input: { title: "New title" } },
    });

    resolveUpdate({ ...previousGuide, title: "Server title", isStarred: false });
    await expect(pending).resolves.toBe(true);

    const merged = applyUpdater(1, { ...previousGuide, title: "New title" });
    expect(merged.title).toBe("Server title");
    expect(merged.isStarred).toBe(true);
    expect(invalidateQueries).toHaveBeenCalledWith({ queryKey: ["/api/v1/guides"] });
    expect(invalidateQueries).toHaveBeenCalledWith({ queryKey: ["/api/v1/guides/starred"] });
  });

  test("rolls back the optimistic title and toasts when the save fails", async () => {
    updateGuide.mockRejectedValueOnce(new Error("Network down"));
    const { result } = renderHook(() => useUpdateGuide(GUIDE_ID, refetchGuide));

    const saved = await result.current.handleUpdateGuide({ title: "New title" });

    expect(saved).toBe(false);
    expect(updateGuide).toHaveBeenCalledWith({
      data: { guideId: GUIDE_ID, input: { title: "New title" } },
    });
    expect(setQueryData).toHaveBeenCalledTimes(2);
    expect(applyUpdater(0, previousGuide).title).toBe("New title");

    const rolledBack = applyUpdater(1, { ...previousGuide, title: "New title" });
    expect(rolledBack.title).toBe("Old title");
    expect(rolledBack.description).toBe("Old description");
    expect(toast.error).toHaveBeenCalledWith("Error", { description: "Network down" });
    expect(invalidateQueries).not.toHaveBeenCalled();
  });

  test("rolls back when the server returns no guide", async () => {
    updateGuide.mockResolvedValueOnce(undefined);
    const { result } = renderHook(() => useUpdateGuide(GUIDE_ID, refetchGuide));

    const saved = await result.current.handleUpdateGuide({ description: "New description" });

    expect(saved).toBe(false);
    expect(setQueryData).toHaveBeenCalledTimes(2);
    expect(applyUpdater(0, previousGuide).description).toBe("New description");
    expect(applyUpdater(1, { ...previousGuide, description: "New description" }).description).toBe(
      "Old description",
    );
    expect(toast.error).toHaveBeenCalledWith("Error", { description: "Failed to save" });
    expect(invalidateQueries).not.toHaveBeenCalled();
  });

  test("rollback does not clobber a newer description saved in the meantime", async () => {
    updateGuide.mockRejectedValueOnce(new Error("Network down"));
    const { result } = renderHook(() => useUpdateGuide(GUIDE_ID, refetchGuide));

    const saved = await result.current.handleUpdateGuide({ description: "New description" });

    expect(saved).toBe(false);
    const rolledBack = applyUpdater(1, {
      ...previousGuide,
      description: "Newer description",
    });
    expect(rolledBack.description).toBe("Newer description");
  });

  test("merges metadata against the refetched guide without an optimistic update", async () => {
    const freshGuide = {
      ...previousGuide,
      metadata: { domains: ["example.com"] },
    } as unknown as Guide;
    refetchGuide.mockResolvedValue(freshGuide);
    updateGuide.mockResolvedValueOnce({
      ...freshGuide,
      metadata: { domains: ["example.com"], logo: { icon: "Rocket" } },
    });
    const { result } = renderHook(() => useUpdateGuide(GUIDE_ID, refetchGuide));

    const saved = await result.current.handleUpdateGuide({
      metadata: { logo: { icon: "Rocket" } },
    });

    expect(saved).toBe(true);
    expect(refetchGuide).toHaveBeenCalledTimes(1);
    expect(mergeGuideMetadataUpdates).toHaveBeenCalledWith(
      { domains: ["example.com"] },
      {
        logo: { icon: "Rocket" },
      },
    );
    expect(updateGuide).toHaveBeenCalledWith({
      data: {
        guideId: GUIDE_ID,
        input: {
          metadata: { domains: ["example.com"], logo: { icon: "Rocket" } },
        },
      },
    });
    expect(cancelQueries).not.toHaveBeenCalled();
    expect(setQueryData).toHaveBeenCalledTimes(1);
    expect(applyUpdater(0, previousGuide).metadata).toEqual({
      domains: ["example.com"],
      logo: { icon: "Rocket" },
    });
  });
});
