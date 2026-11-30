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

export type ScreenshotFrameBuffer = {
  prime: (tabId: number) => Promise<void>;
  take: (tabId: number, clickedAt: string, expectedUrl?: string) => Promise<ScreenshotFrame | null>;
  captureNavigation: (tabId: number, url: string) => Promise<ScreenshotFrame | null>;
  clear: (tabId: number) => void;
  clearAll: () => void;
};

export type ScreenshotService = {
  captureWithThrottle: (
    tabId: number,
    options?: CaptureScreenshotOptions,
  ) => Promise<string | null>;
};
