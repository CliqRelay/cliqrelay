import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, userEvent, within } from "storybook/test";

import {
  activePinnedTab,
  backgroundPinnedTab,
  blockedPinnedTab,
  failedCounts,
  failedStep,
  pendingCounts,
  pendingStep,
  syncedStep,
  uploadingStep,
} from "../__stories__/fixtures";
import { CaptureSessionPanel } from "./CaptureSessionPanel";
import { defaultSmartBlurSettings, toUploadQueueInfo } from "@/models";

const noop = () => {};
const asyncNoop = async () => {};

const meta = {
  title: "Sidepanel/CaptureSessionPanel",
  component: CaptureSessionPanel,
  decorators: [
    (Story) => (
      <div className="flex h-[560px] flex-col">
        <Story />
      </div>
    ),
  ],
  args: {
    status: "recording",
    steps: [pendingStep, uploadingStep, syncedStep],
    uploadQueue: toUploadQueueInfo(pendingCounts),
    isDraining: false,
    guideId: "guide-1",
    stepCount: 3,
    pinnedTab: activePinnedTab,
    isPending: false,
    error: null,
    onPause: asyncNoop,
    onResume: asyncNoop,
    onStop: asyncNoop,
    onCancel: asyncNoop,
    onDeleteStep: noop,
    onDismiss: noop,
    onRetryFailed: noop,
    onDeleteGuide: noop,
    smartBlur: {
      settings: defaultSmartBlurSettings,
      onUpdate: fn(async () => {}),
    },
    smartBlurPickMode: {
      armed: false,
      canToggle: true,
      isPending: false,
      hint: null,
      error: null,
      statusMessage: null,
      onToggle: fn(async () => {}),
    },
  },
} satisfies Meta<typeof CaptureSessionPanel>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Recording: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Recording")).toBeVisible();
    await expect(canvas.getByText("3 steps")).toBeVisible();
    await expect(canvas.getByText("Capturing clicks and inputs across your tabs.")).toBeVisible();
    await expect(canvas.getByRole("button", { name: "Complete capture" })).toBeEnabled();
    await expect(canvas.getByRole("button", { name: "Delete guide" })).toBeVisible();
    await expect(canvas.queryByRole("button", { name: "Cancel recording" })).toBeNull();
  },
};

export const BlockedPinnedTab: Story = {
  args: {
    pinnedTab: blockedPinnedTab,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Captures blocked on this page")).toBeVisible();
    await expect(
      canvas.queryByText("Screenshots for this tab resume when you switch back."),
    ).toBeNull();
  },
};

export const DeferredPinnedTab: Story = {
  args: {
    pinnedTab: backgroundPinnedTab,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(
      canvas.getByText("Screenshots for this tab resume when you switch back."),
    ).toBeVisible();
    await expect(canvas.queryByText("Captures blocked on this page")).toBeNull();
  },
};

export const Paused: Story = {
  args: {
    status: "paused",
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Paused")).toBeVisible();
    await expect(canvas.getByRole("button", { name: "Resume capture" })).toBeVisible();
  },
};

export const Draining: Story = {
  args: {
    status: "stopped",
    isDraining: true,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Finalizing uploads…")).toBeVisible();
    await expect(canvas.getByRole("button", { name: "Delete guide" })).toBeVisible();
    await expect(canvas.queryByRole("button", { name: "Complete capture" })).toBeNull();
    await expect(canvas.queryByRole("button", { name: "Pause capture" })).toBeNull();
    await expect(canvas.queryByRole("button", { name: "Resume capture" })).toBeNull();
  },
};

export const StoppedWithFailedSteps: Story = {
  args: {
    status: "stopped",
    steps: [pendingStep, failedStep],
    uploadQueue: toUploadQueueInfo(failedCounts),
    stepCount: 2,
    onRetryFailed: fn(),
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByRole("button", { name: "Delete guide" })).toBeVisible();
    await expect(canvas.getByRole("button", { name: "Retry 2 failed steps" })).toBeVisible();
    await expect(canvas.queryByRole("button", { name: "Complete capture" })).toBeNull();
    await expect(canvas.queryByRole("button", { name: "Pause capture" })).toBeNull();
    await expect(canvas.queryByRole("button", { name: "Resume capture" })).toBeNull();
  },
};

export const FailedWithRetry: Story = {
  args: {
    status: "recording",
    steps: [pendingStep, failedStep],
    uploadQueue: toUploadQueueInfo(failedCounts),
    stepCount: 2,
    onRetryFailed: fn(),
  },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    const retry = canvas.getByRole("button", { name: "Retry 2 failed steps" });

    await expect(canvas.getByText("Failed")).toBeVisible();
    await userEvent.click(retry);
    await expect(args.onRetryFailed).toHaveBeenCalledTimes(1);
  },
};

export const SmartBlurPopoverReachable: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const body = within(canvasElement.ownerDocument.body);
    await userEvent.click(canvas.getByRole("button", { name: "Smart Blur settings" }));
    await expect(body.getByRole("switch", { name: "Smart Blur" })).toBeInTheDocument();
    await expect(body.getByRole("switch", { name: "Email addresses" })).toBeInTheDocument();
  },
};

export const PickModeActive: Story = {
  args: {
    smartBlurPickMode: {
      armed: true,
      canToggle: true,
      isPending: false,
      hint: null,
      error: null,
      statusMessage: "Pick mode on — click elements to blur or unblur them.",
      onToggle: fn(async () => {}),
    },
  },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    const toggle = canvas.getByRole("button", { name: "Smart Blur pick mode" });

    await expect(
      canvas.getByText("Pick mode on — click elements to blur or unblur them."),
    ).toBeVisible();
    await expect(toggle).toHaveAttribute("aria-pressed", "true");

    await userEvent.click(toggle);
    await expect(args.smartBlurPickMode?.onToggle).toHaveBeenCalledWith(false);
  },
};

export const PickModeArmedWhilePaused: Story = {
  args: {
    status: "paused",
    smartBlurPickMode: {
      armed: true,
      canToggle: true,
      isPending: false,
      hint: "Picking resumes when recording resumes.",
      error: null,
      statusMessage: "Pick mode is armed and resumes when recording resumes.",
      onToggle: fn(async () => {}),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(
      canvas.getByText("Pick mode is armed and resumes when recording resumes."),
    ).toBeVisible();
    await expect(
      canvas.queryByText("Pick mode on — click elements to blur or unblur them."),
    ).toBeNull();
    await expect(canvas.getByRole("button", { name: "Smart Blur pick mode" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
  },
};

export const PickModeDisabledWithHint: Story = {
  args: {
    smartBlurPickMode: {
      armed: false,
      canToggle: false,
      isPending: false,
      hint: "Enable Smart Blur in settings first.",
      error: null,
      statusMessage: null,
      onToggle: fn(async () => {}),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByRole("button", { name: "Smart Blur pick mode" })).toBeDisabled();
    await expect(canvas.getByText("Enable Smart Blur in settings first.")).toBeVisible();
  },
};

export const PickModePending: Story = {
  args: {
    smartBlurPickMode: {
      armed: false,
      canToggle: true,
      isPending: true,
      hint: null,
      error: null,
      statusMessage: null,
      onToggle: fn(async () => {}),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByRole("button", { name: "Smart Blur pick mode" })).toBeDisabled();
  },
};

export const PickModeErrorStrip: Story = {
  args: {
    smartBlurPickMode: {
      armed: false,
      canToggle: true,
      isPending: false,
      hint: null,
      error: "Failed to update pick mode.",
      statusMessage: null,
      onToggle: fn(async () => {}),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Failed to update pick mode.")).toBeVisible();
    await expect(canvas.getByRole("alert")).toBeVisible();
  },
};

export const NoStepsYet: Story = {
  args: {
    steps: [],
    uploadQueue: { pending: 0, inProgress: 0, failed: 0, completed: 0 },
    stepCount: 0,
    guideId: null,
    onCancel: fn(),
  },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    const cancel = canvas.getByRole("button", { name: "Cancel recording" });

    await expect(cancel).toBeVisible();
    await expect(canvas.queryByRole("button", { name: "Delete guide" })).toBeNull();

    await userEvent.click(cancel);
    await expect(args.onCancel).toHaveBeenCalledTimes(1);
  },
};
