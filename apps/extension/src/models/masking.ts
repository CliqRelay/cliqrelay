import { z } from "zod";

export const maskModeSchema = z.enum(["blur", "solid"]);
export type MaskMode = z.infer<typeof maskModeSchema>;

export const MASK_CATEGORIES = [
  "passwords",
  "payment",
  "email",
  "oneTimeCodes",
  "identity",
  "custom",
] as const;

export const maskCategorySchema = z.enum(MASK_CATEGORIES);
export type MaskCategory = z.infer<typeof maskCategorySchema>;

export const maskCategoriesSchema = z.object({
  passwords: z.boolean(),
  payment: z.boolean(),
  email: z.boolean(),
  oneTimeCodes: z.boolean(),
  identity: z.boolean(),
  custom: z.boolean(),
});
export type MaskCategories = z.infer<typeof maskCategoriesSchema>;

export const defaultMaskCategories: MaskCategories = {
  passwords: true,
  payment: true,
  email: false,
  oneTimeCodes: true,
  identity: true,
  custom: true,
};

export const maskCategoryLabels: Record<MaskCategory, string> = {
  passwords: "Passwords",
  payment: "Payment details",
  email: "Email addresses",
  oneTimeCodes: "One-time codes",
  identity: "Identity numbers",
  custom: "Page-marked elements",
};

export const MASK_CATEGORY_SELECTORS: Record<MaskCategory, string[]> = {
  passwords: [
    'input[type="password"]',
    'input[autocomplete*="password"]',
    'input[name*="password" i]',
    'input[id*="password" i]',
    'input[placeholder*="password" i]',
    '[aria-label*="password" i]',
  ],
  payment: [
    'input[autocomplete*="cc-"]',
    'input[name*="card" i]',
    'input[name*="cvv" i]',
    'input[name*="cvc" i]',
    'input[name*="credit" i]',
    'input[placeholder*="card" i]',
    '[aria-label*="card" i]',
    '[aria-label*="cvv" i]',
  ],
  email: [
    'input[type="email"]',
    'input[autocomplete="email"]',
    'input[name*="email" i]',
    'input[id*="email" i]',
  ],
  oneTimeCodes: [
    'input[autocomplete*="one-time-code"]',
    'input[name*="otp" i]',
    'input[name*="2fa" i]',
    'input[name*="mfa" i]',
    '[aria-label*="one-time" i]',
  ],
  identity: [
    'input[name*="ssn" i]',
    'input[name*="social" i]',
    'input[name*="passport" i]',
    'input[name*="pin" i]',
    '[aria-label*="ssn" i]',
  ],
  custom: ['[data-mask="true"]', "[data-sensitive]", ".private-data"],
};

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
