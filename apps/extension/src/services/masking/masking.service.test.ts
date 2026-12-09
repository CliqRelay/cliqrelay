// @vitest-environment jsdom
import { beforeEach, describe, expect, test, vi } from "vitest";

import { collectMaskConfig, collectSensitiveElements, toMaskBox } from "./masking.service";
import { defaultMaskCategories } from "@/models";

const stubRect = (
  element: Element,
  rect: { left: number; top: number; width: number; height: number },
) => {
  vi.spyOn(element, "getBoundingClientRect").mockReturnValue({
    ...rect,
    right: rect.left + rect.width,
    bottom: rect.top + rect.height,
    x: rect.left,
    y: rect.top,
    toJSON: () => ({}),
  } as DOMRect);
};

const expectBox = (
  box: { x: number; y: number; width: number; height: number } | null,
  expected: { x: number; y: number; width: number; height: number },
) => {
  expect(box).not.toBeNull();
  expect(box?.x).toBeCloseTo(expected.x);
  expect(box?.y).toBeCloseTo(expected.y);
  expect(box?.width).toBeCloseTo(expected.width);
  expect(box?.height).toBeCloseTo(expected.height);
};

beforeEach(() => {
  document.body.innerHTML = "";
});

describe("masking service", () => {
  test("collects sensitive fields and explicit mask targets", () => {
    const password = document.createElement("input");
    password.type = "password";
    const card = document.createElement("input");
    card.name = "cardNumber";
    const email = document.createElement("input");
    email.type = "email";
    const marked = document.createElement("div");
    marked.dataset.mask = "true";
    const ordinary = document.createElement("input");
    ordinary.type = "text";
    document.body.append(password, card, email, marked, ordinary);

    for (const element of [password, card, email, marked, ordinary]) {
      stubRect(element, { left: 0, top: 0, width: 100, height: 20 });
    }

    const elements = collectSensitiveElements(document, {
      ...defaultMaskCategories,
      email: true,
    });

    expect(elements).toContain(password);
    expect(elements).toContain(card);
    expect(elements).toContain(email);
    expect(elements).toContain(marked);
    expect(elements).not.toContain(ordinary);
  });

  test("respects disabled categories", () => {
    const password = document.createElement("input");
    password.type = "password";
    const email = document.createElement("input");
    email.type = "email";
    document.body.append(password, email);

    for (const element of [password, email]) {
      stubRect(element, { left: 0, top: 0, width: 100, height: 20 });
    }

    const elements = collectSensitiveElements(document, {
      ...defaultMaskCategories,
      email: false,
    });

    expect(elements).toContain(password);
    expect(elements).not.toContain(email);
  });

  test("normalizes element rectangles against the viewport", () => {
    const element = document.createElement("input");
    document.body.append(element);
    stubRect(element, { left: 100, top: 50, width: 200, height: 100 });

    expectBox(toMaskBox(element, { width: 1000, height: 500 }), {
      x: 0.1,
      y: 0.1,
      width: 0.2,
      height: 0.2,
    });
  });

  test("clips boxes to the viewport", () => {
    const element = document.createElement("input");
    document.body.append(element);
    stubRect(element, { left: 900, top: 400, width: 200, height: 200 });

    expectBox(toMaskBox(element, { width: 1000, height: 500 }), {
      x: 0.9,
      y: 0.8,
      width: 0.1,
      height: 0.2,
    });
  });

  test("returns no config when nothing sensitive is visible", () => {
    const input = document.createElement("input");
    input.type = "text";
    document.body.append(input);
    stubRect(input, { left: 0, top: 0, width: 100, height: 20 });

    expect(
      collectMaskConfig(document, { width: 1000, height: 500 }, "blur", defaultMaskCategories),
    ).toBeUndefined();
  });

  test("returns the configured mode with collected boxes", () => {
    const password = document.createElement("input");
    password.type = "password";
    document.body.append(password);
    stubRect(password, { left: 10, top: 20, width: 100, height: 30 });

    const config = collectMaskConfig(
      document,
      { width: 1000, height: 500 },
      "solid",
      defaultMaskCategories,
    );

    expect(config?.mode).toBe("solid");
    expect(config?.boxes).toHaveLength(1);
    expectBox(config?.boxes[0] ?? null, { x: 0.01, y: 0.04, width: 0.1, height: 0.06 });
  });
});
