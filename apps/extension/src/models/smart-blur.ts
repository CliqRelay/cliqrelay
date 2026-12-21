import { z } from "zod";

export const smartBlurPresetKeys = ["emailAddresses", "phoneNumbers", "apiKeys"] as const;

export const smartBlurPresetKeySchema = z.enum(smartBlurPresetKeys);
export type SmartBlurPresetKey = z.infer<typeof smartBlurPresetKeySchema>;

export const smartBlurPresets: ReadonlyArray<{
  key: SmartBlurPresetKey;
  label: string;
  description: string;
}> = [
  {
    key: "emailAddresses",
    label: "Email addresses",
    description: "Blur email addresses on pages and in captures.",
  },
  {
    key: "phoneNumbers",
    label: "Phone numbers",
    description: "Blur phone numbers on pages and in captures.",
  },
  { key: "apiKeys", label: "API keys", description: "Blur API keys on pages and in captures." },
];

export const smartBlurPresetsSchema = z.object({
  emailAddresses: z.boolean(),
  phoneNumbers: z.boolean(),
  apiKeys: z.boolean(),
});
export type SmartBlurPresets = z.infer<typeof smartBlurPresetsSchema>;

export const smartBlurSettingsSchema = z.object({
  enabled: z.boolean(),
  presets: smartBlurPresetsSchema,
});
export type SmartBlurSettings = z.infer<typeof smartBlurSettingsSchema>;

export const defaultSmartBlurSettings: SmartBlurSettings = {
  enabled: false,
  presets: {
    emailAddresses: true,
    phoneNumbers: true,
    apiKeys: true,
  },
};

export const isSmartBlurActive = (settings: SmartBlurSettings): boolean =>
  settings.enabled && smartBlurPresetKeys.some((key) => settings.presets[key]);

export const enabledSmartBlurPresetKeys = (settings: SmartBlurSettings): SmartBlurPresetKey[] =>
  isSmartBlurActive(settings) ? smartBlurPresetKeys.filter((key) => settings.presets[key]) : [];

export const smartBlurPickModeSchema = z.boolean();
export type SmartBlurPickMode = z.infer<typeof smartBlurPickModeSchema>;

export type SmartBlurPickModeStore = {
  get: () => Promise<boolean>;
  set: (enabled: boolean) => Promise<void>;
  watch: (listener: (enabled: boolean) => void) => () => void;
};

export const SMART_BLUR_MASK_HOST_ID = "cliqrelay-smart-blur-mask-host";
export const SMART_BLUR_ID_ATTRIBUTE = "data-cliqrelay-blur-id";

export type SmartBlurRedactionSource =
  | { kind: "auto"; presetKey: SmartBlurPresetKey }
  | { kind: "manual" };

export const SMART_BLUR_MANUAL_SOURCE = "manual";

export const smartBlurAutoSourceKey = (presetKey: SmartBlurPresetKey): string =>
  `auto:${presetKey}`;

export const smartBlurSourceKey = (source: SmartBlurRedactionSource): string =>
  source.kind === "manual" ? SMART_BLUR_MANUAL_SOURCE : smartBlurAutoSourceKey(source.presetKey);

export type SmartBlurRedactionState = "masked" | "dismissed";

export type SmartBlurRedactionEntry = {
  id: string;
  element: Element;
  sources: ReadonlySet<string>;
  state: SmartBlurRedactionState;
  visible: boolean;
  lastVisibleAt: number;
};

export type SmartBlurRegisterOptions = {
  forceVisible?: boolean;
};

export type SmartBlurMask = {
  mask: (element: Element, id: string) => void;
  unmask: (element: Element) => void;
  isMasked: (element: Element) => boolean;
  getId: (element: Element) => string | undefined;
  clear: () => void;
  suppress: () => Promise<void>;
  restore: () => void;
  setOutlinesVisible: (visible: boolean) => void;
  dispose: () => void;
};

export type SmartBlurRedactionRegistry = {
  register: (
    element: Element,
    source: SmartBlurRedactionSource,
    options?: SmartBlurRegisterOptions,
  ) => SmartBlurRedactionEntry | null;
  registerAutoSources: (
    element: Element,
    presetKeys: Iterable<SmartBlurPresetKey>,
    options?: SmartBlurRegisterOptions,
  ) => SmartBlurRedactionEntry | null;
  replaceAutoSources: (
    element: Element,
    presetKeys: Iterable<SmartBlurPresetKey>,
  ) => SmartBlurRedactionEntry | null;
  removeSource: (element: Element, source: SmartBlurRedactionSource) => void;
  removeAutoSource: (element: Element, presetKey: SmartBlurPresetKey) => void;
  removeAutoSourcesForPreset: (presetKey: SmartBlurPresetKey) => void;
  removeAllAutoSources: () => void;
  dismiss: (elementOrId: Element | string) => void;
  restore: (elementOrId: Element | string) => void;
  toggle: (element: Element) => SmartBlurRedactionEntry | null;
  entries: () => ReadonlyArray<SmartBlurRedactionEntry>;
  getByElement: (element: Element) => SmartBlurRedactionEntry | null;
  getById: (id: string) => SmartBlurRedactionEntry | null;
  findEntryForElement: (element: Element) => SmartBlurRedactionEntry | null;
  findAncestorEntry: (element: Element) => SmartBlurRedactionEntry | null;
  isDismissed: (element: Element) => boolean;
  clearPending: (element: Element) => void;
  pruneDisconnected: () => void;
  clear: () => void;
  dispose: () => void;
};

export type SmartBlurScanner = {
  start: () => void;
  stop: () => void;
  dispose: () => void;
  scanDocument: () => void;
  scanElement: (element: Element) => void;
  scanViewportSync: (budgetMs?: number) => number;
  flushMutations: () => void;
  enqueueReentry: (element: Element) => void;
  flushReentry: () => void;
};

export type SmartBlurPicker = {
  enable: () => void;
  disable: () => void;
  isEnabled: () => boolean;
  clear: () => void;
  dispose: () => void;
  suppressOutlines: () => Promise<void>;
  restoreOutlines: () => void;
};

export type SmartBlurContentController = {
  setPickModeEnabled: (enabled: boolean) => void;
  suppressOutlines: () => Promise<void>;
  restoreOutlines: () => void;
  dispose: () => void;
};

export type PiiMatch = {
  presetKey: SmartBlurPresetKey;
  start: number;
  end: number;
  text: string;
};
