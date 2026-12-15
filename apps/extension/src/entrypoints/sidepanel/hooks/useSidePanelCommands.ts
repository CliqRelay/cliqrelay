import { browser } from "wxt/browser";

import {
  type ExtensionSettings,
  extensionSettingsSchema,
  type SidePanelCommand,
  sidePanelCommandSchema,
  sidePanelCommandType,
} from "@/models";

const sendCommand = async (command: SidePanelCommand): Promise<unknown> => {
  try {
    return await browser.runtime.sendMessage(sidePanelCommandSchema.parse(command));
  } catch (error) {
    console.error("[sidepanel] Failed to send command:", error);
    return undefined;
  }
};

const getSettings = async (): Promise<ExtensionSettings | undefined> => {
  const response = await sendCommand({
    type: sidePanelCommandType,
    command: "get_settings",
  });
  const parsed = extensionSettingsSchema.safeParse(response);

  return parsed.success ? parsed.data : undefined;
};

const getMediaStreamId = (): Promise<string | undefined> => {
  const tabCapture = browser.tabCapture;
  if (!tabCapture || typeof tabCapture.getMediaStreamId !== "function") {
    return Promise.resolve(undefined);
  }

  try {
    return tabCapture.getMediaStreamId({}).catch((error: unknown) => {
      console.warn("[sidepanel] Failed to create a tab stream id:", error);
      return undefined;
    });
  } catch (error) {
    console.warn("[sidepanel] Failed to create a tab stream id:", error);
    return Promise.resolve(undefined);
  }
};

const recordingCommand = async (
  command: "start_recording" | "resume_recording",
): Promise<unknown> => {
  const streamId = await getMediaStreamId();
  return sendCommand({
    type: sidePanelCommandType,
    command,
    ...(streamId !== undefined ? { streamId } : {}),
  });
};

export const sidePanelCommands = {
  startRecording: () => recordingCommand("start_recording"),
  pauseRecording: () => sendCommand({ type: sidePanelCommandType, command: "pause_recording" }),
  resumeRecording: () => recordingCommand("resume_recording"),
  stopRecording: () => sendCommand({ type: sidePanelCommandType, command: "stop_recording" }),
  cancelRecording: () => sendCommand({ type: sidePanelCommandType, command: "cancel_recording" }),
  dismissStep: (stepId: string) =>
    sendCommand({
      type: sidePanelCommandType,
      command: "dismiss_step",
      stepId,
    }),
  deleteStep: (stepId: string) =>
    sendCommand({
      type: sidePanelCommandType,
      command: "delete_step",
      stepId,
    }),
  deleteGuide: (guideId: string) =>
    sendCommand({
      type: sidePanelCommandType,
      command: "delete_guide",
      guideId,
    }),
  retryFailed: (sessionId?: string) =>
    sendCommand({
      type: sidePanelCommandType,
      command: "retry_failed",
      ...(sessionId ? { sessionId } : {}),
    }),
  discardSession: (sessionId: string) =>
    sendCommand({
      type: sidePanelCommandType,
      command: "discard_session",
      sessionId,
    }),
  discardUserData: () =>
    sendCommand({
      type: sidePanelCommandType,
      command: "discard_user_data",
    }),
  getSettings,
  setPickMode: async (enabled: boolean): Promise<boolean | undefined> => {
    const command: SidePanelCommand = {
      type: sidePanelCommandType,
      command: "set_pick_mode",
      pickMode: enabled,
    };
    try {
      const response = await browser.runtime.sendMessage(sidePanelCommandSchema.parse(command));
      return typeof response === "boolean" ? response : undefined;
    } catch (error) {
      console.error("[sidepanel] Failed to send command:", error);
      return undefined;
    }
  },
  updateSettings: async (payload: Partial<ExtensionSettings>) => {
    const command: SidePanelCommand = {
      type: sidePanelCommandType,
      command: "update_settings",
      payload,
    };
    try {
      return await browser.runtime.sendMessage(sidePanelCommandSchema.parse(command));
    } catch (error) {
      console.error("[sidepanel] Failed to send command:", error);
      throw error instanceof Error ? error : new Error("Failed to update settings.");
    }
  },
} as const;

export const useSidePanelCommands = () => sidePanelCommands;
