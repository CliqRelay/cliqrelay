import { z } from "zod";

import { StepAction } from "@repo/api-client";
import { CliqRelayEvents } from "@repo/data-commons";

import { targetElementSchema } from "./elements";
import { maskConfigSchema, type MaskConfig } from "./masking";
import { getValidationResult } from "./validation";
import { RUNTIME_MESSAGE_TYPES } from "@/constants/runtime-message-types";

const stepActionValues = Object.values(StepAction) as [
  (typeof StepAction)[keyof typeof StepAction],
  ...(typeof StepAction)[keyof typeof StepAction][],
];
const stepActionSchema = z.enum(stepActionValues);

export const recentCaptureSchema = z.object({
  action: z.string(),
  url: z.string(),
  capturedAt: z.string(),
  screenshotUrl: z.string().optional(),
  failed: z.boolean().optional(),
});
export type RecentCapture = z.infer<typeof recentCaptureSchema>;

// Schemas

export const captureActionSchema = stepActionSchema;
export type CaptureAction = StepAction;

export const captureEventPayloadSchema = z.object({
  captureId: z.string().optional(),
  action: captureActionSchema,
  url: z.string(),
  capturedAt: z.string(),
  tabId: z.string().optional(),
  targetElement: targetElementSchema.optional(),
  screenshotUrl: z.string().optional(),
  navigationUrl: z.string().optional(),
  typedText: z.string().optional(),
  typingSessionId: z.string().optional(),
  typingComplete: z.boolean().optional(),
  keyCombo: z.string().optional(),
  mask: maskConfigSchema.optional(),
});
export type CaptureEventPayload = z.infer<typeof captureEventPayloadSchema>;

export const captureBridgeMessageSchema = z.object({
  source: z.enum(["content-script", "background"]),
  type: z.enum(CliqRelayEvents),
  payload: captureEventPayloadSchema,
});
export type CaptureBridgeMessage = z.infer<typeof captureBridgeMessageSchema>;

export const validateCaptureBridgeMessage = (data: unknown) =>
  getValidationResult(data, captureBridgeMessageSchema);

export const primeScreenshotMessageSchema = z.object({
  type: z.literal(RUNTIME_MESSAGE_TYPES.PRIME_SCREENSHOT),
  captureId: z.string().min(1),
  url: z.string(),
});
export type PrimeScreenshotMessage = z.infer<typeof primeScreenshotMessageSchema>;

export const validatePrimeScreenshotMessage = (data: unknown) =>
  getValidationResult(data, primeScreenshotMessageSchema);

// Types

export type CaptureSink = (message: CaptureBridgeMessage) => void | Promise<void>;

export type PrimeScreenshotSink = (captureId: string, url: string) => void | Promise<void>;

export type CaptureServiceDependencies = {
  sink: CaptureSink;
  primeScreenshot?: PrimeScreenshotSink;
  shouldPrime?: () => boolean;
  collectMasks?: () => MaskConfig | undefined;
  capturePreferences?: () => {
    captureClicks: boolean;
    captureInput: boolean;
  };
};

export type CaptureService = {
  start: (root?: Document) => () => void;
};

export type ProcessedScreenshot = {
  screenshotBlob: Blob;
  thumbnailBlob: Blob;
  width: number;
  height: number;
};

export type CapturedStepEntry = {
  storagePath: string;
  stepId?: string;
  guideId?: string;
  tabId: number;
};

export type CaptureMetadataEntry = {
  action: string;
  url: string;
  capturedAt: string;
  actionText?: string;
  targetElement?: {
    clickX?: number;
    clickY?: number;
    viewportWidth?: number;
    viewportHeight?: number;
  };
};

export type CaptureProcessor = {
  processCapture: (
    message: CaptureBridgeMessage,
    tabId: number,
  ) => Promise<{
    stepId: string;
    guideId: string;
    screenshotUrl: string;
    storagePath: string;
    thumbnailBase64: string;
    navStepId?: string;
    navUrl?: string;
    navCapturedAt?: string;
    navScreenshotUrl?: string;
    navThumbnail?: string;
  } | null>;
};

export type CreateStepWithoutScreenshot = (
  captureId: string,
  message: CaptureBridgeMessage,
) => Promise<void>;
