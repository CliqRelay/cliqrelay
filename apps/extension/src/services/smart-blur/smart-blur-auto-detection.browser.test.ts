import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { createSmartBlurMask } from "./smart-blur-mask.service";
import { createSmartBlurRedactionRegistry } from "./smart-blur-redaction-registry.service";
import { createSmartBlurScanner } from "./smart-blur-scanner.service";
import type { SmartBlurMask, SmartBlurRedactionRegistry, SmartBlurScanner } from "@/models";
import { SMART_BLUR_ID_ATTRIBUTE } from "@/models";

describe("smart blur automatic detection in a real browser", () => {
  let attachShadowSpy: ReturnType<typeof vi.spyOn>;
  let mask: SmartBlurMask;
  let registry: SmartBlurRedactionRegistry;
  let scanner: SmartBlurScanner;

  beforeEach(() => {
    attachShadowSpy = vi.spyOn(HTMLElement.prototype, "attachShadow");
    document.body.innerHTML = `
      <p id="visible" style="height: 40px">john.doe@example.com</p>
      <p id="offscreen" style="margin-top: 3000px; height: 40px">john.doe@example.com</p>`;
    mask = createSmartBlurMask(document);
    registry = createSmartBlurRedactionRegistry({ mask, root: document });
    scanner = createSmartBlurScanner({
      registry,
      root: document,
      getEnabledPresets: () => ["emailAddresses"],
    });
  });

  afterEach(() => {
    scanner.dispose();
    registry.dispose();
    mask.dispose();
    attachShadowSpy.mockRestore();
    document.body.innerHTML = "";
    window.scrollTo(0, 0);
  });

  test("visible emails blur immediately and offscreen emails blur only when they approach the viewport", async () => {
    scanner.start();

    const visible = document.getElementById("visible") as Element;
    const offscreen = document.getElementById("offscreen") as Element;

    await vi.waitFor(() => expect(visible.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy());
    expect(offscreen.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();

    offscreen.scrollIntoView();

    await vi.waitFor(() => expect(offscreen.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy());
  });
});
