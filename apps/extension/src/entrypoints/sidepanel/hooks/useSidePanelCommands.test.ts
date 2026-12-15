import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  sendMessage: vi.fn(),
  getMediaStreamId: vi.fn(),
}));

vi.mock("wxt/browser", () => ({
  browser: {
    runtime: { sendMessage: mocks.sendMessage },
    tabCapture: { getMediaStreamId: mocks.getMediaStreamId },
  },
}));

import { sidePanelCommands } from "./useSidePanelCommands";
import { sidePanelCommandType } from "@/models";

describe("sidePanelCommands", () => {
  beforeEach(() => {
    mocks.sendMessage.mockReset();
    mocks.sendMessage.mockResolvedValue(undefined);
    mocks.getMediaStreamId.mockReset();
    mocks.getMediaStreamId.mockResolvedValue(undefined);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  test("sends recording commands as runtime messages", async () => {
    await sidePanelCommands.startRecording();
    await sidePanelCommands.pauseRecording();
    await sidePanelCommands.resumeRecording();
    await sidePanelCommands.stopRecording();
    await sidePanelCommands.cancelRecording();

    expect(mocks.sendMessage.mock.calls.map(([message]) => message)).toEqual([
      { type: sidePanelCommandType, command: "start_recording" },
      { type: sidePanelCommandType, command: "pause_recording" },
      { type: sidePanelCommandType, command: "resume_recording" },
      { type: sidePanelCommandType, command: "stop_recording" },
      { type: sidePanelCommandType, command: "cancel_recording" },
    ]);
  });

  test("sends a tab stream id with start and resume while the gesture is hot", async () => {
    mocks.getMediaStreamId.mockResolvedValue("stream-1");

    await sidePanelCommands.startRecording();
    await sidePanelCommands.resumeRecording();

    expect(mocks.getMediaStreamId).toHaveBeenCalledWith({});
    expect(mocks.sendMessage.mock.calls.map(([message]) => message)).toEqual([
      { type: sidePanelCommandType, command: "start_recording", streamId: "stream-1" },
      { type: sidePanelCommandType, command: "resume_recording", streamId: "stream-1" },
    ]);
  });

  test("requests the stream id synchronously from the click handler", () => {
    const recording = sidePanelCommands.startRecording();

    expect(mocks.getMediaStreamId).toHaveBeenCalledTimes(1);
    return recording;
  });

  test("falls back to capture when the browser cannot create a stream id", async () => {
    mocks.getMediaStreamId.mockRejectedValue(new Error("tab capture unavailable"));

    await sidePanelCommands.startRecording();

    expect(mocks.sendMessage).toHaveBeenCalledWith({
      type: sidePanelCommandType,
      command: "start_recording",
    });
  });

  test("sends local-sync commands with their targets", async () => {
    await sidePanelCommands.dismissStep("step-1");
    await sidePanelCommands.deleteStep("step-2");
    await sidePanelCommands.deleteGuide("guide-1");
    await sidePanelCommands.retryFailed("session-1");
    await sidePanelCommands.retryFailed();
    await sidePanelCommands.discardSession("session-1");
    await sidePanelCommands.discardUserData();

    expect(mocks.sendMessage.mock.calls.map(([message]) => message)).toEqual([
      { type: sidePanelCommandType, command: "dismiss_step", stepId: "step-1" },
      { type: sidePanelCommandType, command: "delete_step", stepId: "step-2" },
      { type: sidePanelCommandType, command: "delete_guide", guideId: "guide-1" },
      { type: sidePanelCommandType, command: "retry_failed", sessionId: "session-1" },
      { type: sidePanelCommandType, command: "retry_failed" },
      { type: sidePanelCommandType, command: "discard_session", sessionId: "session-1" },
      { type: sidePanelCommandType, command: "discard_user_data" },
    ]);
  });

  test("fetches and validates settings", async () => {
    const settings = {
      smartBlur: {
        enabled: false,
        presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
      },
    };
    mocks.sendMessage.mockResolvedValue(settings);

    await expect(sidePanelCommands.getSettings()).resolves.toEqual(settings);
    expect(mocks.sendMessage).toHaveBeenCalledWith({
      type: sidePanelCommandType,
      command: "get_settings",
    });
  });

  test("returns undefined for an invalid settings response", async () => {
    mocks.sendMessage.mockResolvedValue({ nope: true });

    await expect(sidePanelCommands.getSettings()).resolves.toBeUndefined();
  });

  test("sends settings updates", async () => {
    const payload = {
      smartBlur: {
        enabled: true,
        presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
      },
    };

    await sidePanelCommands.updateSettings(payload);

    expect(mocks.sendMessage).toHaveBeenCalledWith({
      type: sidePanelCommandType,
      command: "update_settings",
      payload,
    });
  });

  test("sends set_pick_mode and returns the armed boolean", async () => {
    mocks.sendMessage.mockResolvedValue(true);

    await expect(sidePanelCommands.setPickMode(true)).resolves.toBe(true);
    expect(mocks.sendMessage).toHaveBeenCalledWith({
      type: sidePanelCommandType,
      command: "set_pick_mode",
      pickMode: true,
    });

    mocks.sendMessage.mockResolvedValue(false);
    await expect(sidePanelCommands.setPickMode(false)).resolves.toBe(false);
    expect(mocks.sendMessage).toHaveBeenLastCalledWith({
      type: sidePanelCommandType,
      command: "set_pick_mode",
      pickMode: false,
    });
  });

  test("swallows a missing background receiver", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    mocks.sendMessage.mockRejectedValue(new Error("Could not establish connection"));

    await expect(sidePanelCommands.stopRecording()).resolves.toBeUndefined();
    expect(console.error).toHaveBeenCalled();
  });
});
