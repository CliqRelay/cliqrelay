import { z } from "zod";

export const MAX_REDACTION_BOXES = 100;
export const MIN_REDACTION_BOX_SIZE = 0.005;
const BOUNDS_EPSILON = 1e-6;
const OVERLAP_EPSILON = 1e-6;

export const maskModeSchema = z.enum(["blur", "solid"]);
export type MaskMode = z.infer<typeof maskModeSchema>;

export const redactionBoxSchema = z
  .object({
    x: z.number().min(0).max(1),
    y: z.number().min(0).max(1),
    width: z.number().min(MIN_REDACTION_BOX_SIZE).max(1),
    height: z.number().min(MIN_REDACTION_BOX_SIZE).max(1),
    mode: maskModeSchema,
  })
  .refine(
    (box) => box.x + box.width <= 1 + BOUNDS_EPSILON && box.y + box.height <= 1 + BOUNDS_EPSILON,
    {
      message: "Box exceeds image bounds",
    },
  );
export type RedactionBox = z.infer<typeof redactionBoxSchema>;

export const boxesOverlap = (a: RedactionBox, b: RedactionBox): boolean => {
  const overlapWidth = Math.min(a.x + a.width, b.x + b.width) - Math.max(a.x, b.x);
  const overlapHeight = Math.min(a.y + a.height, b.y + b.height) - Math.max(a.y, b.y);
  return overlapWidth > OVERLAP_EPSILON && overlapHeight > OVERLAP_EPSILON;
};

export const redactionBoxesSchema = z
  .array(redactionBoxSchema)
  .min(1)
  .max(MAX_REDACTION_BOXES)
  .superRefine((boxes, ctx) => {
    boxes.forEach((box, index) => {
      const collides = boxes.slice(0, index).some((other) => boxesOverlap(box, other));
      if (collides) {
        ctx.addIssue({
          code: "custom",
          message: "Redaction boxes must not overlap",
          path: [index],
        });
      }
    });
  });
export type RedactionBoxes = z.infer<typeof redactionBoxesSchema>;

export const appliedRedactionsSchema = z.object({
  boxes: redactionBoxesSchema,
  appliedAt: z.iso.datetime(),
  appliedBy: z.string().min(1),
});
export type AppliedRedactions = z.infer<typeof appliedRedactionsSchema>;
