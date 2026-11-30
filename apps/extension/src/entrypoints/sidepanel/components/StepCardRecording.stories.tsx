import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, userEvent, waitFor, within } from "storybook/test";

import { pendingStep, syncedStep } from "../__stories__/fixtures";
import { StepCardRecording } from "./StepCardRecording";

const meta = {
  title: "Sidepanel/StepCardRecording",
  component: StepCardRecording,
  args: {
    step: syncedStep,
    stepNumber: 1,
    onDelete: fn(),
    onDismiss: fn(),
  },
} satisfies Meta<typeof StepCardRecording>;

export default meta;
type Story = StoryObj<typeof meta>;

export const DeletingSyncedStepUsesLocalId: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    const body = within(canvasElement.ownerDocument.body);

    await userEvent.click(canvas.getByRole("button", { name: "Step actions" }));
    await userEvent.click(body.getByRole("menuitem", { name: "Delete" }));

    await expect(args.onDelete).toHaveBeenCalledWith(syncedStep.jobId, syncedStep.actionText);
    await expect(args.onDismiss).not.toHaveBeenCalled();
  },
};

export const DismissingPendingStepUsesLocalId: Story = {
  args: {
    step: pendingStep,
  },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    const body = within(canvasElement.ownerDocument.body);

    await userEvent.click(canvas.getByRole("button", { name: "Step actions" }));
    await userEvent.click(body.getByRole("menuitem", { name: "Dismiss" }));

    await expect(args.onDismiss).toHaveBeenCalledWith(pendingStep.jobId);
    await expect(args.onDelete).not.toHaveBeenCalled();
  },
};

export const QueuedWithScreenshotSkeleton: Story = {
  args: {
    step: pendingStep,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const placeholder = canvas.getByRole("status", { name: "Screenshot pending" });

    await waitFor(() => expect(canvas.getByText("Queued")).toBeVisible());
    await waitFor(() => expect(placeholder).toBeVisible());
    await expect(placeholder).toHaveClass("min-h-32");
    await expect(canvas.queryByRole("img", { name: "Screenshot" })).toBeNull();
  },
};

export const QueuedWideViewportKeepsMinimumHeight: Story = {
  args: {
    step: {
      ...pendingStep,
      targetElement: {
        ...pendingStep.targetElement,
        viewportWidth: 5120,
        viewportHeight: 1080,
      },
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const placeholder = canvas.getByRole("status", { name: "Screenshot pending" });

    await waitFor(() => expect(placeholder).toBeVisible());
    await expect(placeholder).toHaveClass("min-h-32");
    await expect(placeholder.getBoundingClientRect().height).toBeGreaterThanOrEqual(128);
    await expect(canvas.queryByRole("img", { name: "Screenshot" })).toBeNull();
  },
};

export const StepWithoutScreenshotShowsNoPlaceholder: Story = {
  args: {
    step: {
      ...pendingStep,
      screenshotPending: false,
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await waitFor(() => expect(canvas.getByText("Queued")).toBeVisible());
    await expect(canvas.queryByRole("status", { name: "Screenshot pending" })).toBeNull();
    await expect(canvas.queryByRole("img", { name: "Screenshot" })).toBeNull();
  },
};
