export type ScreenshotResult = {
  dataUrl: string;
  tabId: number;
  capturedAt: string;
};

export type CaptureVisibleTab = (
  windowId: number,
  options?: { format?: "png" | "jpeg"; quality?: number },
) => Promise<string>;

export type GetTab = (tabId: number) => Promise<{ windowId: number; url?: string }>;

export type CaptureScreenshotOptions = {
  hideHighlightFirst?: boolean;
  expectedUrl?: string;
};

export type ScreenshotFrame = {
  dataUrl: string;
  capturedAt: number;
  blob: Blob;
};

export type ScreenshotFrameBuffer = {
  prime: (tabId: number) => Promise<void>;
  take: (tabId: number, clickedAt: string, expectedUrl?: string) => Promise<ScreenshotFrame | null>;
  captureNavigation: (tabId: number, url: string) => Promise<ScreenshotFrame | null>;
  clear: (tabId?: number) => void;
};
