import { describe, expect, test } from "vitest";

import { isCapturableUrl, isSamePageUrl, stripHash } from "./url";

describe("isCapturableUrl", () => {
  test.each(["https://angular.dev", "http://localhost:3000", "file:///tmp/page.html"])(
    "accepts %s",
    (url) => {
      expect(isCapturableUrl(url)).toBe(true);
    },
  );

  test.each(["chrome://settings", "about:blank", "javascript:void(0)", "not a url"])(
    "rejects %s",
    (url) => {
      expect(isCapturableUrl(url)).toBe(false);
    },
  );
});

describe("stripHash", () => {
  test("removes the fragment and keeps the query", () => {
    expect(stripHash("https://angular.dev/guide?tab=1#section")).toBe(
      "https://angular.dev/guide?tab=1",
    );
  });

  test("returns the input unchanged when it cannot be parsed", () => {
    expect(stripHash("not a url")).toBe("not a url");
  });
});

describe("isSamePageUrl", () => {
  test("ignores the fragment", () => {
    expect(
      isSamePageUrl("https://angular.dev/guide#intro", "https://angular.dev/guide#setup"),
    ).toBe(true);
  });

  test("detects a different path or query", () => {
    expect(isSamePageUrl("https://angular.dev/guide", "https://angular.dev/docs")).toBe(false);
    expect(isSamePageUrl("https://angular.dev/guide?a=1", "https://angular.dev/guide?a=2")).toBe(
      false,
    );
  });
});
