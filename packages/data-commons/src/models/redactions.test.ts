import { describe, expect, test } from "vitest";

import { redactionBoxesSchema, redactionBoxSchema } from "./redactions";

describe("redactionBoxSchema", () => {
  test("accepts a box inside the image", () => {
    expect(
      redactionBoxSchema.safeParse({ x: 0.1, y: 0.2, width: 0.3, height: 0.4, mode: "blur" })
        .success,
    ).toBe(true);
  });

  test("rejects a box outside the image", () => {
    expect(
      redactionBoxSchema.safeParse({ x: 0.9, y: 0.2, width: 0.3, height: 0.4, mode: "solid" })
        .success,
    ).toBe(false);
  });

  test("rejects a box below the minimum size", () => {
    expect(
      redactionBoxSchema.safeParse({ x: 0.1, y: 0.2, width: 0.001, height: 0.4, mode: "blur" })
        .success,
    ).toBe(false);
  });

  test("rejects an unknown mask mode", () => {
    expect(
      redactionBoxSchema.safeParse({ x: 0.1, y: 0.2, width: 0.3, height: 0.4, mode: "pixelate" })
        .success,
    ).toBe(false);
  });

  test("rejects non-finite coordinates", () => {
    expect(
      redactionBoxSchema.safeParse({ x: Infinity, y: 0.2, width: 0.3, height: 0.4, mode: "blur" })
        .success,
    ).toBe(false);
    expect(
      redactionBoxSchema.safeParse({ x: 0.1, y: 0.2, width: Number.NaN, height: 0.4, mode: "blur" })
        .success,
    ).toBe(false);
  });
});

describe("redactionBoxesSchema", () => {
  test("accepts adjacent boxes with different mask modes", () => {
    const result = redactionBoxesSchema.safeParse([
      { x: 0.1, y: 0.1, width: 0.2, height: 0.2, mode: "solid" },
      { x: 0.3, y: 0.1, width: 0.2, height: 0.2, mode: "blur" },
    ]);
    expect(result.success).toBe(true);
  });

  test("accepts overlapping boxes", () => {
    const result = redactionBoxesSchema.safeParse([
      { x: 0.1, y: 0.1, width: 0.3, height: 0.3, mode: "blur" },
      { x: 0.2, y: 0.2, width: 0.3, height: 0.3, mode: "solid" },
    ]);
    expect(result.success).toBe(true);
  });

  test("rejects an empty list", () => {
    expect(redactionBoxesSchema.safeParse([]).success).toBe(false);
  });

  test("accepts 250 boxes and rejects 251", () => {
    const makeBoxes = (count: number) =>
      Array.from({ length: count }, (_, index) => ({
        x: (index % 20) * 0.05,
        y: Math.floor(index / 20) * 0.05,
        width: 0.04,
        height: 0.04,
        mode: "blur" as const,
      }));
    expect(redactionBoxesSchema.safeParse(makeBoxes(250)).success).toBe(true);
    expect(redactionBoxesSchema.safeParse(makeBoxes(251)).success).toBe(false);
  });
});
