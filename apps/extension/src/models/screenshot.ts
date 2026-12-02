import { z } from "zod";

export type ScreenshotResult = {
  dataUrl: string;
  tabId: number;
  capturedAt: string;
  url?: string;
};

export type CaptureVisibleTab = (
  windowId: number,
  options?: { format?: "png" | "jpeg"; quality?: number },
) => Promise<string>;

export type GetTab = (
  tabId: number,
) => Promise<{ windowId: number; url?: string; active: boolean }>;

export type CaptureScreenshotOptions = {
  hideHighlightFirst?: boolean;
  expectedUrl?: string;
};

export type ScreenshotFrame = {
  dataUrl: string;
  capturedAt: number;
  url?: string;
};

export const streamFrameSchema = z.object({
  dataUrl: z.string().min(1),
  width: z.number().int().positive(),
  height: z.number().int().positive(),
  capturedAt: z.number().int().nonnegative(),
});
export type StreamFrame = z.infer<typeof streamFrameSchema>;

export const streamCommandResponseSchema = z.object({
  ok: z.boolean(),
});
export type StreamCommandResponse = z.infer<typeof streamCommandResponseSchema>;

export type OffscreenStream = {
  start: (streamId: string, tabId: number) => Promise<boolean>;
  stop: () => Promise<void>;
  rehydrate: () => Promise<void>;
  isActive: () => boolean;
  getTabId: () => number | undefined;
};

export const pendingFrameSchema = z.object({
  dataUrl: z.string().min(1),
  tabId: z.number().int().nonnegative(),
  url: z.string(),
  capturedAt: z.number().int().nonnegative(),
});
export type PendingFrame = z.infer<typeof pendingFrameSchema>;

export type PendingFrameCaptureInput = {
  tabId: number;
  windowId: number;
  captureId: string;
  url?: string;
};

export type PendingFrameConsumeOptions = {
  tabId: number;
  expectedUrl?: string;
};

export type PendingFrameStore = {
  get: (keys: string[] | null) => Promise<Record<string, unknown>>;
  set: (items: Record<string, unknown>) => Promise<void>;
  remove: (keys: string | string[]) => Promise<void>;
};

export type PendingFrameService = {
  capture: (input: PendingFrameCaptureInput) => Promise<PendingFrame | null>;
  consume: (captureId: string, options: PendingFrameConsumeOptions) => Promise<PendingFrame | null>;
  discard: (captureId: string) => Promise<void>;
  clearAll: () => Promise<void>;
  prune: () => Promise<void>;
};

export type PendingFrameCaptureFailureReason =
  | "quota"
  | "tab-inactive"
  | "restricted-page"
  | "unknown";

export type FrameSource = {
  captureInteraction: (
    tabId: number,
    clickedAt: string,
    captureId?: string,
  ) => Promise<ScreenshotFrame | null>;
  captureNavigation: (tabId: number, url: string) => Promise<ScreenshotFrame | null>;
  isStreamActive: () => boolean;
  isStreamTab: (tabId: number) => boolean;
};
