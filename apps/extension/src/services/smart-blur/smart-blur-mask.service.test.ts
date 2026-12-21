// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { createSmartBlurMask } from "./smart-blur-mask.service";
import type { SmartBlurMask } from "@/models";
import { SMART_BLUR_ID_ATTRIBUTE, SMART_BLUR_MASK_HOST_ID } from "@/models";
import { SMART_BLUR_RADIUS_PX } from "@/utils/constants";

describe("smart blur mask service", () => {
  let attachShadowSpy: ReturnType<typeof vi.spyOn>;
  let mask: SmartBlurMask;
  let secret: HTMLSpanElement;

  const getMaskShadowRoot = (): ShadowRoot =>
    attachShadowSpy.mock.results.at(-1)?.value as ShadowRoot;

  const getMaskBoxes = (): HTMLDivElement[] => [...getMaskShadowRoot().querySelectorAll("div")];

  const stubRect = () => {
    vi.spyOn(secret, "getBoundingClientRect").mockReturnValue({
      x: 10,
      y: 20,
      width: 100,
      height: 40,
      top: 20,
      left: 10,
      right: 110,
      bottom: 60,
      toJSON: () => ({}),
    } as DOMRect);
  };

  beforeEach(() => {
    attachShadowSpy = vi.spyOn(HTMLElement.prototype, "attachShadow");
    document.body.innerHTML = `<span id="secret">secret</span>`;
    secret = document.getElementById("secret") as HTMLSpanElement;
    mask = createSmartBlurMask(document);
  });

  afterEach(() => {
    mask.dispose();
    attachShadowSpy.mockRestore();
    vi.restoreAllMocks();
    document.body.innerHTML = "";
  });

  test("mask applies blur and the entry id, unmask removes both and restores the filter", () => {
    mask.mask(secret, "entry-1");

    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBe("entry-1");
    expect(secret.style.getPropertyValue("filter")).toBe(`blur(${SMART_BLUR_RADIUS_PX}px)`);

    mask.unmask(secret);

    expect(secret.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(secret.style.getPropertyValue("filter")).toBe("");
    expect(document.getElementById(SMART_BLUR_MASK_HOST_ID)).toBeNull();
  });

  test("re-masking reapplies blur after the page wipes the style attribute", () => {
    secret.style.setProperty("filter", "brightness(1.2)", "important");
    mask.mask(secret, "entry-1");
    secret.style.removeProperty("filter");
    expect(secret.style.getPropertyValue("filter")).toBe("");

    mask.mask(secret, "entry-1");

    expect(secret.style.getPropertyValue("filter")).toContain(`blur(${SMART_BLUR_RADIUS_PX}px)`);

    mask.unmask(secret);
    expect(secret.style.getPropertyValue("filter")).toBe("brightness(1.2)");
  });

  test("double-masking keeps the original filter and a single outline box", () => {
    secret.style.setProperty("filter", "brightness(1.2)", "important");
    mask.mask(secret, "entry-1");
    mask.mask(secret, "entry-1");

    expect(secret.style.getPropertyValue("filter")).toContain("brightness(1.2)");
    expect(secret.style.getPropertyValue("filter")).toContain(`blur(${SMART_BLUR_RADIUS_PX}px)`);
    expect(getMaskBoxes()).toHaveLength(1);

    mask.unmask(secret);
    expect(secret.style.getPropertyValue("filter")).toBe("brightness(1.2)");
    expect(secret.style.getPropertyPriority("filter")).toBe("important");
  });

  test("outlines render only while visible, and suppress hides them for screenshots", async () => {
    stubRect();
    mask.mask(secret, "entry-1");

    await vi.waitFor(() => expect(getMaskBoxes()[0]?.style.display).toBe("none"));
    mask.setOutlinesVisible(true);
    await vi.waitFor(() => expect(getMaskBoxes()[0]?.style.display).toBe("block"));

    const suppressing = mask.suppress();
    expect(getMaskBoxes()[0]?.style.display).toBe("none");
    await suppressing;

    mask.restore();
    await vi.waitFor(() => expect(getMaskBoxes()[0]?.style.display).toBe("block"));

    mask.setOutlinesVisible(false);
    expect(getMaskBoxes()[0]?.style.display).toBe("none");
  });
});
