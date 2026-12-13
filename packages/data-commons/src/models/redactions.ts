import { z } from "zod";

export const MAX_REDACTION_BOXES = 250;
export const MIN_REDACTION_BOX_SIZE = 0.005;
const BOUNDS_EPSILON = 1e-6;

export const maskModeSchema = z.enum(["blur", "solid"]);
export type MaskMode = z.infer<typeof maskModeSchema>;

export const redactionBoxSchema = z
  .object({
    x: z.number().finite().min(0).max(1),
    y: z.number().finite().min(0).max(1),
    width: z.number().finite().min(MIN_REDACTION_BOX_SIZE).max(1),
    height: z.number().finite().min(MIN_REDACTION_BOX_SIZE).max(1),
    mode: maskModeSchema,
  })
  .refine(
    (box) => box.x + box.width <= 1 + BOUNDS_EPSILON && box.y + box.height <= 1 + BOUNDS_EPSILON,
    {
      message: "Box exceeds image bounds",
    },
  );
export type RedactionBox = z.infer<typeof redactionBoxSchema>;

export const redactionBoxesSchema = z.array(redactionBoxSchema).min(1).max(MAX_REDACTION_BOXES);
export type RedactionBoxes = z.infer<typeof redactionBoxesSchema>;
