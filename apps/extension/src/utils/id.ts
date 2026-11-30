export const generateCaptureId = (): string =>
  `capture_${Date.now()}_${Math.random().toString(36).slice(2, 9)}`;

export type GenerateCaptureId = typeof generateCaptureId;

export const createId = (): string => {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }

  return generateCaptureId();
};
