import { describe, expect, test } from "vitest";

import { MAX_REDACTION_BOXES, redactionBoxesSchema, redactionBoxSchema } from "./redactions";

describe("redactionBoxSchema", () => {
  test("accepts a box inside the image", () => {
    expect(redactionBoxSchema.safeParse({ x: 0.1, y: 0.2, width: 0.3, height: 0.4 }).success).toBe(
      true,
    );
  });

  test("rejects a box outside the image", () => {
    expect(redactionBoxSchema.safeParse({ x: 0.9, y: 0.2, width: 0.3, height: 0.4 }).success).toBe(
      false,
    );
  });

  test("rejects a box below the minimum size", () => {
    expect(
      redactionBoxSchema.safeParse({ x: 0.1, y: 0.2, width: 0.001, height: 0.4 }).success,
    ).toBe(false);
  });
});

describe("redactionBoxesSchema", () => {
  test("accepts adjacent boxes", () => {
    const result = redactionBoxesSchema.safeParse([
      { x: 0.1, y: 0.1, width: 0.2, height: 0.2 },
      { x: 0.3, y: 0.1, width: 0.2, height: 0.2 },
    ]);
    expect(result.success).toBe(true);
  });

  test("rejects overlapping boxes", () => {
    const result = redactionBoxesSchema.safeParse([
      { x: 0.1, y: 0.1, width: 0.3, height: 0.3 },
      { x: 0.2, y: 0.2, width: 0.3, height: 0.3 },
    ]);
    expect(result.success).toBe(false);
  });

  test("rejects an empty list", () => {
    expect(redactionBoxesSchema.safeParse([]).success).toBe(false);
  });

  test("rejects more boxes than the limit", () => {
    const boxes = Array.from({ length: MAX_REDACTION_BOXES + 1 }, (_, index) => ({
      x: (index % 10) * 0.1,
      y: Math.floor(index / 10) * 0.1,
      width: 0.05,
      height: 0.05,
    }));
    expect(redactionBoxesSchema.safeParse(boxes).success).toBe(false);
  });
});
