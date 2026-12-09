import { z } from "zod";

export const maskModeSchema = z.enum(["blur", "solid"]);
export type MaskMode = z.infer<typeof maskModeSchema>;

export const maskBoxSchema = z.object({
  x: z.number().min(0).max(1),
  y: z.number().min(0).max(1),
  width: z.number().min(0).max(1),
  height: z.number().min(0).max(1),
});
export type MaskBox = z.infer<typeof maskBoxSchema>;

export const maskConfigSchema = z.object({
  boxes: z.array(maskBoxSchema),
  mode: maskModeSchema,
});
export type MaskConfig = z.infer<typeof maskConfigSchema>;

export type ProcessScreenshotOptions = {
  mask?: MaskConfig;
};
