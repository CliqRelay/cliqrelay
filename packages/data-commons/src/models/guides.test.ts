import { describe, expect, test } from "vitest";

import {
  buildFaviconLogoFromUrl,
  buildFaviconUrl,
  buildProbeFaviconUrl,
  getDisplayedGuideDomains,
  getGuideDomainLabel,
  getGuideDomains,
  getGuideExcludedDomains,
  getGuideLogo,
  guideDomainListSchema,
  guideLogoSchema,
  normalizeGuideDomain,
  setGuideDomains,
  setGuideExcludedDomains,
  setGuideLogo,
} from "./guides";

describe("guideLogoSchema", () => {
  test("accepts a url-only logo", () => {
    expect(guideLogoSchema.safeParse({ url: "https://example.com/favicon.png" }).success).toBe(
      true,
    );
  });

  test("accepts an icon and backgroundColor logo", () => {
    expect(guideLogoSchema.safeParse({ icon: "Rocket", backgroundColor: "#abc123" }).success).toBe(
      true,
    );
  });

  test.each([
    [
      "mixed shapes",
      { url: "https://example.com/f.png", icon: "Rocket", backgroundColor: "#abc123" },
    ],
    ["extra keys", { url: "https://example.com/f.png", extra: true }],
    ["missing url value", { url: "" }],
    ["relative url", { url: "/favicon.png" }],
    ["missing slash url", { url: "https:/example.com/logo.png" }],
    ["triple slash url", { url: "https:///example.com/logo.png" }],
    ["quadruple slash url", { url: "https:////example.com/logo.png" }],
    ["backslash host url", { url: "https://\\example.com/logo.png" }],
    ["whitespace padded url", { url: " https://example.com/logo.png " }],
    ["empty hostname url", { url: "https://:443/logo.png" }],
    ["out of range port url", { url: "https://example.com:65536/logo.png" }],
    ["zero port url", { url: "https://example.com:0/logo.png" }],
    ["non-http scheme", { url: "ftp://example.com/f.png" }],
    ["missing backgroundColor", { icon: "Rocket" }],
    ["missing icon", { backgroundColor: "#abc123" }],
    ["empty icon", { icon: "  ", backgroundColor: "#abc123" }],
    ["short hex colour", { icon: "Rocket", backgroundColor: "#abc" }],
    ["named colour", { icon: "Rocket", backgroundColor: "red" }],
    ["non-object", "Rocket"],
  ])("rejects %s", (_name, logo) => {
    expect(guideLogoSchema.safeParse(logo).success).toBe(false);
  });
});

const faviconServiceUrl = "https://favicon.example.com/{hostname}";

describe("buildFaviconUrl", () => {
  test("builds the favicon URL from a bare domain", () => {
    expect(buildFaviconUrl("react.dev", faviconServiceUrl)).toBe(
      "https://favicon.example.com/react.dev",
    );
  });

  test("strips www. and paths from full URLs", () => {
    expect(buildFaviconUrl("https://www.react.dev/docs/getting-started", faviconServiceUrl)).toBe(
      "https://favicon.example.com/react.dev",
    );
  });

  test("honours a custom favicon service template", () => {
    expect(buildFaviconUrl("react.dev", "https://example.com/icons/{hostname}.png")).toBe(
      "https://example.com/icons/react.dev.png",
    );
  });

  test.each(["", "   ", "not a domain", "https://exa mple.com", "file:///tmp/x.html"])(
    "returns null for %j",
    (value) => {
      expect(buildFaviconUrl(value, faviconServiceUrl)).toBeNull();
    },
  );
});

describe("buildFaviconLogoFromUrl", () => {
  test("honours a custom favicon service template", () => {
    expect(
      buildFaviconLogoFromUrl(
        "https://www.typescriptlang.org/docs/",
        "https://example.com/icons/{hostname}.png",
      ),
    ).toEqual({ url: "https://example.com/icons/typescriptlang.org.png" });
  });

  test("derives a logo from a page URL synchronously", () => {
    expect(
      buildFaviconLogoFromUrl("https://www.typescriptlang.org/docs/", faviconServiceUrl),
    ).toEqual({
      url: "https://favicon.example.com/typescriptlang.org",
    });
  });

  test.each(["file:///Users/me/page.html", "chrome://extensions", "about:blank", ""])(
    "returns null for %j",
    (value) => {
      expect(buildFaviconLogoFromUrl(value, faviconServiceUrl)).toBeNull();
    },
  );
});

describe("getGuideLogo", () => {
  test("reads a valid logo and ignores other metadata keys", () => {
    expect(
      getGuideLogo({ source: "extension", logo: { icon: "Rocket", backgroundColor: "#123abc" } }),
    ).toEqual({
      icon: "Rocket",
      backgroundColor: "#123abc",
    });
  });

  test.each([null, {}, { logo: null }, { logo: { url: "ftp://x/y" } }, { logo: "x" }])(
    "returns null for %j",
    (metadata) => {
      expect(getGuideLogo(metadata as Record<string, unknown> | null)).toBeNull();
    },
  );

  test("returns null for undefined metadata", () => {
    expect(getGuideLogo(undefined)).toBeNull();
  });
});

describe("setGuideLogo", () => {
  test("adds, replaces and removes the logo while preserving other keys", () => {
    const withSource = { source: "extension" };

    expect(setGuideLogo(withSource, { url: "https://example.com/f.png" })).toEqual({
      source: "extension",
      logo: { url: "https://example.com/f.png" },
    });
    expect(
      setGuideLogo(
        { source: "extension", logo: { url: "https://example.com/f.png" } },
        { icon: "Rocket", backgroundColor: "#abc123" },
      ),
    ).toEqual({ source: "extension", logo: { icon: "Rocket", backgroundColor: "#abc123" } });
    expect(
      setGuideLogo({ source: "extension", logo: { url: "https://example.com/f.png" } }, null),
    ).toEqual({ source: "extension" });
    expect(setGuideLogo(null, { icon: "Rocket", backgroundColor: "#abc123" })).toEqual({
      logo: { icon: "Rocket", backgroundColor: "#abc123" },
    });
    expect(withSource).toEqual({ source: "extension" });
  });
});

describe("normalizeGuideDomain", () => {
  test.each([
    ["react.dev", "react.dev"],
    ["  React.DEV  ", "react.dev"],
    ["https://www.react.dev/docs/getting-started", "react.dev"],
    ["http://react.dev/", "react.dev"],
    ["www.typescriptlang.org/docs/", "typescriptlang.org"],
    ["docs.react.dev/guide", "docs.react.dev"],
  ])("normalises %j to %j", (value, expected) => {
    expect(normalizeGuideDomain(value)).toBe(expected);
  });

  test.each([
    "",
    "   ",
    "localhost",
    "react",
    "not a domain",
    "https://exa mple.com",
    "file:///tmp/guide.html",
    "chrome://extensions",
    "about:blank",
    "ftp://example.com/guide",
    "-bad.dev",
    "bad-.dev",
    "example.c",
    "127.0.0.1",
  ])("returns null for %j", (value) => {
    expect(normalizeGuideDomain(value)).toBeNull();
  });

  test("single-label hosts stay allowed for favicons but not for guide domains", () => {
    expect(buildFaviconUrl("localhost", faviconServiceUrl)).toBe(
      "https://favicon.example.com/localhost",
    );
    expect(normalizeGuideDomain("localhost")).toBeNull();
  });
});

describe("guideDomainListSchema", () => {
  test("accepts a normalised list", () => {
    expect(guideDomainListSchema.safeParse(["react.dev", "angular.dev"]).success).toBe(true);
  });

  test.each([
    ["not normalised", ["React.dev"]],
    ["www prefix", ["www.react.dev"]],
    ["single label", ["localhost"]],
    ["duplicate", ["react.dev", "react.dev"]],
    ["not an array", "react.dev"],
    ["non-string entry", [42]],
  ])("rejects %s", (_name, value) => {
    expect(guideDomainListSchema.safeParse(value).success).toBe(false);
  });
});

describe("guide domain metadata helpers", () => {
  test("getGuideDomains reads, normalises and dedupes stored domains", () => {
    expect(
      getGuideDomains({ domains: ["React.dev", "www.react.dev", "angular.dev", "bad host"] }),
    ).toEqual(["react.dev", "angular.dev"]);
    expect(getGuideDomains(null)).toEqual([]);
    expect(getGuideDomains({ domains: "react.dev" })).toEqual([]);
  });

  test("getGuideExcludedDomains reads camelCase and snake_case keys", () => {
    expect(getGuideExcludedDomains({ excludedDomains: ["react.dev"] })).toEqual(["react.dev"]);
    expect(getGuideExcludedDomains({ excluded_domains: ["react.dev"] })).toEqual(["react.dev"]);
    expect(getGuideExcludedDomains(undefined)).toEqual([]);
  });

  test("setGuideDomains and setGuideExcludedDomains preserve other keys and keep empty lists", () => {
    const metadata = {
      source: "extension",
      domains: ["react.dev"],
      excludedDomains: ["vuejs.org"],
    };
    expect(setGuideDomains(metadata, ["angular.dev"])).toEqual({
      source: "extension",
      domains: ["angular.dev"],
      excludedDomains: ["vuejs.org"],
    });
    expect(setGuideDomains(metadata, [])).toEqual({
      source: "extension",
      domains: [],
      excludedDomains: ["vuejs.org"],
    });
    expect(setGuideExcludedDomains(metadata, ["react.dev"])).toEqual({
      source: "extension",
      domains: ["react.dev"],
      excludedDomains: ["react.dev"],
    });
    expect(setGuideExcludedDomains(setGuideExcludedDomains(metadata, []), [])).toHaveProperty(
      "excludedDomains",
      [],
    );
    expect(metadata.domains).toEqual(["react.dev"]);
  });

  test("getDisplayedGuideDomains unions step then manual domains minus tombstones", () => {
    const metadata = {
      domains: ["angular.dev", "react.dev"],
      excludedDomains: ["vuejs.org"],
    };
    expect(getDisplayedGuideDomains(metadata, ["react.dev", "svelte.dev", "vuejs.org"])).toEqual([
      "react.dev",
      "svelte.dev",
      "angular.dev",
    ]);
  });
});

describe("getGuideDomainLabel", () => {
  test.each([
    ["react.dev", "React"],
    ["www.react.dev", "React"],
    ["typescriptlang.org", "Typescriptlang"],
    ["docs.react.dev", "React"],
    ["ui.shadcn.com", "Shadcn"],
    ["angular.dev", "Angular"],
    ["example.co.uk", "Example"],
    ["www.example.co.uk", "Example"],
  ])("labels %s as %s", (hostname, expected) => {
    expect(getGuideDomainLabel(hostname)).toBe(expected);
  });
});

describe("buildProbeFaviconUrl", () => {
  test("forces throw-error-on-404=true onto the configured service URL", () => {
    expect(
      buildProbeFaviconUrl("react.dev", "https://favicon.example.com/{hostname}?larger=true"),
    ).toBe("https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true");
    expect(
      buildProbeFaviconUrl(
        "react.dev",
        "https://favicon.example.com/{hostname}?throw-error-on-404=false",
      ),
    ).toBe("https://favicon.example.com/react.dev?throw-error-on-404=true");
  });

  test("returns null for an invalid domain", () => {
    expect(buildProbeFaviconUrl("not a domain", faviconServiceUrl)).toBeNull();
  });
});
