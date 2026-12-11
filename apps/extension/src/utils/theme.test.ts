// @vitest-environment jsdom
import { describe, expect, test, vi } from "vitest";

import { syncTheme } from "./theme";

const createMedia = (matches: boolean) => {
  let listener: (() => void) | undefined;

  const media = {
    matches,
    addEventListener: vi.fn((_event: string, callback: () => void) => {
      listener = callback;
    }),
    removeEventListener: vi.fn(),
  };

  const setMatches = (next: boolean) => {
    media.matches = next;
    listener?.();
  };

  return { media, setMatches };
};

describe("syncTheme", () => {
  test("adds the dark class when the system prefers dark", () => {
    const root = document.createElement("div");
    const { media } = createMedia(true);

    syncTheme(root, media);

    expect(root.classList.contains("dark")).toBe(true);
  });

  test("reacts to system theme changes", () => {
    const root = document.createElement("div");
    const { media, setMatches } = createMedia(false);

    syncTheme(root, media);
    expect(root.classList.contains("dark")).toBe(false);

    setMatches(true);
    expect(root.classList.contains("dark")).toBe(true);

    setMatches(false);
    expect(root.classList.contains("dark")).toBe(false);
  });

  test("removes the listener on cleanup", () => {
    const root = document.createElement("div");
    const { media } = createMedia(false);

    const cleanup = syncTheme(root, media);
    cleanup();

    expect(media.removeEventListener).toHaveBeenCalledWith("change", expect.any(Function));
  });
});
