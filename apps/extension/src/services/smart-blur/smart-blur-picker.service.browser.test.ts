import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { userEvent } from "vitest/browser";

import { createSmartBlurPicker } from "./smart-blur-picker.service";
import type { SmartBlurPicker } from "@/models";
import { SMART_BLUR_ID_ATTRIBUTE, SMART_BLUR_MASK_HOST_ID } from "@/models";
import { SMART_BLUR_RADIUS_PX } from "@/utils/constants";

const FIXTURE = `
  <main style="padding: 24px">
    <button id="save" type="button" style="width: 120px; height: 40px">Save</button>
    <a id="docs" href="https://example.com" style="display: block; margin-top: 16px">Docs</a>
  </main>
`;

describe("smart blur picker in a real browser", () => {
  let attachShadowSpy: ReturnType<typeof vi.spyOn>;
  let picker: SmartBlurPicker;
  let save: HTMLButtonElement;

  const getMaskBox = (): HTMLDivElement | undefined =>
    (attachShadowSpy.mock.results.at(-1)?.value as ShadowRoot | undefined)?.querySelector("div") ??
    undefined;

  const expectOutlineOverSave = () =>
    vi.waitFor(() => {
      const box = getMaskBox() as HTMLDivElement | undefined;
      expect(box?.style.display).toBe("block");
      const rect = save.getBoundingClientRect();
      const boxRect = (box as HTMLDivElement).getBoundingClientRect();
      expect(Math.round(boxRect.width)).toBe(Math.round(rect.width));
      expect(Math.round(boxRect.height)).toBe(Math.round(rect.height));
      expect(Math.round(boxRect.left)).toBe(Math.round(rect.left));
      expect(Math.round(boxRect.top)).toBe(Math.round(rect.top));
    });

  beforeEach(() => {
    attachShadowSpy = vi.spyOn(HTMLElement.prototype, "attachShadow");
    document.body.innerHTML = FIXTURE;
    save = document.getElementById("save") as HTMLButtonElement;
    picker = createSmartBlurPicker(document);
  });

  afterEach(() => {
    picker.dispose();
    attachShadowSpy.mockRestore();
    document.body.innerHTML = "";
  });

  test("a real click blurs the element and never reaches the page", async () => {
    const onClick = vi.fn();
    save.addEventListener("click", onClick);
    picker.enable();

    await userEvent.click(save);

    expect(onClick).not.toHaveBeenCalled();
    expect(save.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
    expect(save.style.getPropertyValue("filter")).toBe(`blur(${SMART_BLUR_RADIUS_PX}px)`);
  });

  test("a second real click unblurs the element and still never reaches the page", async () => {
    const onClick = vi.fn();
    save.addEventListener("click", onClick);
    picker.enable();

    await userEvent.click(save);
    await userEvent.click(save);

    expect(onClick).not.toHaveBeenCalled();
    expect(save.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeNull();
    expect(save.style.getPropertyValue("filter")).toBe("");
  });

  test("clicks reach the page again after disable, and blurs are kept", async () => {
    const onClick = vi.fn();
    save.addEventListener("click", onClick);
    picker.enable();
    await userEvent.click(save);

    picker.disable();
    await userEvent.click(save);

    expect(onClick).toHaveBeenCalledTimes(1);
    expect(save.getAttribute(SMART_BLUR_ID_ATTRIBUTE)).toBeTruthy();
  });

  test("shows a dashed red outline box over the blurred element", async () => {
    picker.enable();
    await userEvent.click(save);

    await expectOutlineOverSave();
    const box = getMaskBox();
    const style = getComputedStyle(box as HTMLDivElement);
    expect(style.borderStyle).toBe("dashed");
    expect(style.borderColor).toBe("rgb(248, 113, 113)");
    expect(style.pointerEvents).toBe("none");
    expect(document.getElementById(SMART_BLUR_MASK_HOST_ID)).not.toBeNull();
  });

  test("removes the outline when the element is unblurred again", async () => {
    picker.enable();
    await userEvent.click(save);
    await expectOutlineOverSave();

    await userEvent.click(save);

    expect(document.getElementById(SMART_BLUR_MASK_HOST_ID)).toBeNull();
  });

  test("hides outlines while disabled and shows them again on enable", async () => {
    picker.enable();
    await userEvent.click(save);
    await expectOutlineOverSave();

    picker.disable();
    expect(getMaskBox()?.style.display).toBe("none");

    picker.enable();
    await expectOutlineOverSave();
  });

  test("suppressOutlines hides outlines for screenshots and restoreOutlines shows them again", async () => {
    picker.enable();
    await userEvent.click(save);
    await expectOutlineOverSave();

    const suppressing = picker.suppressOutlines();
    expect(getMaskBox()?.style.display).toBe("none");
    await suppressing;

    picker.restoreOutlines();
    await expectOutlineOverSave();
  });
});
