import { describe, expect, test } from "vitest";

import {
  getGuideIdFromDashboardPath,
  getGuideLinkAudience,
  getGuideLogoContrastColor,
  getPublicGuideUrl,
  getStepGuideDomains,
  kebabToLucideIconName,
  lucideIconNameToKebab,
  mergeGuideMetadataUpdates,
  PUBLIC_DRAFT_HINT,
} from "./guides";

describe("getGuideIdFromDashboardPath", () => {
  test.each(["/dashboard/guides/abc-123", "/dashboard/guides/abc-123/"])(
    "extracts the guide id from %s",
    (pathname) => {
      expect(getGuideIdFromDashboardPath(pathname)).toBe("abc-123");
    },
  );

  test.each([
    "/dashboard",
    "/dashboard/guides",
    "/dashboard/guides/",
    "/dashboard/starred/abc-123",
  ])("returns null for %s", (pathname) => {
    expect(getGuideIdFromDashboardPath(pathname)).toBeNull();
  });
});

describe("getPublicGuideUrl", () => {
  test("builds the signed-out guide URL on the given origin", () => {
    expect(getPublicGuideUrl("https://app.cliqrelay.com", "abc-123")).toBe(
      "https://app.cliqrelay.com/guides/abc-123",
    );
  });
});

describe("lucide icon name conversion", () => {
  test.each([
    { pascal: "Rocket", kebab: "rocket" },
    { pascal: "ArrowUpRight", kebab: "arrow-up-right" },
    { pascal: "FileText", kebab: "file-text" },
    { pascal: "SquareArrowOutUpRight", kebab: "square-arrow-out-up-right" },
    { pascal: "Heading1", kebab: "heading-1" },
    { pascal: "Axis3d", kebab: "axis-3d" },
    { pascal: "Building2", kebab: "building-2" },
    { pascal: "CalendarCheck2", kebab: "calendar-check-2" },
  ])("converts $pascal to $kebab", ({ pascal, kebab }) => {
    expect(lucideIconNameToKebab(pascal)).toBe(kebab);
    expect(kebabToLucideIconName(kebab)).toBe(pascal);
  });

  test.each(["heading-1", "arrow-down-0-1", "axis-3d", "building-2", "calendar-check-2"])(
    "preserves catalogue kebab name %s",
    (kebab) => {
      expect(lucideIconNameToKebab(kebab)).toBe(kebab);
    },
  );
});

describe("getGuideLogoContrastColor", () => {
  test("returns a dark colour on light backgrounds", () => {
    expect(getGuideLogoContrastColor("#ffffff")).toBe("#111827");
    expect(getGuideLogoContrastColor("#abc123")).toBe("#111827");
  });

  test("returns white on dark backgrounds and for invalid colours", () => {
    expect(getGuideLogoContrastColor("#000000")).toBe("#ffffff");
    expect(getGuideLogoContrastColor("#1e3a8a")).toBe("#ffffff");
    expect(getGuideLogoContrastColor("not-a-colour")).toBe("#ffffff");
  });
});

describe("getStepGuideDomains", () => {
  test("dedupes www and scheme variants preserving first-seen order", () => {
    expect(
      getStepGuideDomains([
        { url: "https://www.react.dev/docs" },
        { url: "http://react.dev/" },
        { url: "https://angular.dev/" },
        { url: "https://www.react.dev/guide" },
      ]),
    ).toEqual(["react.dev", "angular.dev"]);
  });

  test("skips null, non-http and dotless step urls", () => {
    expect(
      getStepGuideDomains([
        { url: null },
        {},
        { url: "chrome://extensions" },
        { url: "file:///tmp/guide.html" },
        { url: "about:blank" },
        { url: "http://localhost:3000/" },
        { url: "not a url" },
        { url: "https://svelte.dev/tutorial" },
      ]),
    ).toEqual(["svelte.dev"]);
  });
});

describe("mergeGuideMetadataUpdates", () => {
  const freshMetadata = {
    source: "extension",
    logo: { url: "https://example.com/old.png" },
    domains: ["react.dev"],
  };

  test("clears the logo when the update carries an explicit logo null", () => {
    const merged = mergeGuideMetadataUpdates(freshMetadata, { logo: null });

    expect(merged).toEqual({ source: "extension", domains: ["react.dev"] });
    expect(merged).not.toHaveProperty("logo");
  });

  test("sets the logo from the update onto fresh metadata", () => {
    expect(
      mergeGuideMetadataUpdates(freshMetadata, {
        logo: { icon: "Rocket", backgroundColor: "#abc123" },
      }),
    ).toEqual({
      source: "extension",
      logo: { icon: "Rocket", backgroundColor: "#abc123" },
      domains: ["react.dev"],
    });
  });

  test("keeps the fresh logo when the update only changes domains", () => {
    expect(mergeGuideMetadataUpdates(freshMetadata, { domains: ["angular.dev"] })).toEqual({
      source: "extension",
      logo: { url: "https://example.com/old.png" },
      domains: ["angular.dev"],
    });
  });

  test("applies excluded domains from the snake_case key", () => {
    expect(mergeGuideMetadataUpdates(freshMetadata, { excluded_domains: ["react.dev"] })).toEqual({
      source: "extension",
      logo: { url: "https://example.com/old.png" },
      domains: ["react.dev"],
      excludedDomains: ["react.dev"],
    });
  });

  test("clears the logo for a null metadata update", () => {
    expect(mergeGuideMetadataUpdates(freshMetadata, null)).toEqual({
      source: "extension",
      domains: ["react.dev"],
    });
  });
});

describe("getGuideLinkAudience", () => {
  test.each([
    {
      visibility: "public",
      status: "published",
      expected: "Anyone with the link can view this guide",
    },
    { visibility: "public", status: "draft", expected: PUBLIC_DRAFT_HINT },
    { visibility: "team", status: "published", expected: "Only your team can view this guide" },
    { visibility: "private", status: "draft", expected: "Only you can view this guide" },
  ] as const)("$visibility $status guide: $expected", ({ visibility, status, expected }) => {
    expect(getGuideLinkAudience({ visibility, status })).toBe(expected);
  });
});
