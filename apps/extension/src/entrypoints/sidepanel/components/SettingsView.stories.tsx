import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, userEvent, waitFor, within } from "storybook/test";

import {
  emptyCounts,
  failedCounts,
  failedSessionSummary,
  pendingCounts,
  settings,
  syncedSessionSummary,
} from "../__stories__/fixtures";
import { SettingsView } from "./SettingsView";

const meta = {
  title: "Sidepanel/SettingsView",
  component: SettingsView,
  args: {
    settings,
    onUpdate: fn(),
    localSync: {
      counts: pendingCounts,
      sessions: [syncedSessionSummary],
      otherSessions: [],
      onRetryFailed: fn(),
      onDiscardSession: fn(),
      onDiscardUserData: fn(),
    },
  },
} satisfies Meta<typeof SettingsView>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Mask sensitive fields")).toBeVisible();
    const masking = canvas.getByRole("switch", { name: "Mask sensitive fields" });
    await expect(masking).toBeVisible();
    await expect(getComputedStyle(masking).backgroundColor).not.toBe("rgba(0, 0, 0, 0)");
    await expect(canvas.queryByRole("switch", { name: "Capture clicks" })).not.toBeInTheDocument();
    await expect(canvas.queryByRole("switch", { name: "Capture input" })).not.toBeInTheDocument();
    await expect(canvas.getByText("Local sync")).toBeVisible();
    await expect(canvas.getByText("Synced")).toBeVisible();
  },
};

export const AutoSavesOnToggle: Story = {
  play: async ({ canvasElement, args }) => {
    await userEvent.click(
      within(canvasElement).getByRole("switch", { name: "Mask sensitive fields" }),
    );
    await expect(args.onUpdate).toHaveBeenCalledWith({
      masking: expect.objectContaining({ enabled: true }),
    });
  },
};

export const MaskingCategories: Story = {
  args: {
    settings: {
      ...settings,
      masking: { ...settings.masking, enabled: true },
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await waitFor(() => expect(canvas.getByText("Fields to mask")).toBeVisible());
    await expect(canvas.getByRole("switch", { name: "Email addresses" })).toBeVisible();
  },
};

export const WithFailedLocalSteps: Story = {
  args: {
    localSync: {
      counts: failedCounts,
      sessions: [failedSessionSummary],
      otherSessions: [],
      onRetryFailed: fn(),
      onDiscardSession: fn(),
      onDiscardUserData: fn(),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("2 steps failed to sync")).toBeVisible();
    await expect(canvas.getByRole("button", { name: "Retry all failed" })).toBeVisible();
  },
};

export const NoLocalData: Story = {
  args: {
    localSync: {
      counts: emptyCounts,
      sessions: [],
      otherSessions: [],
      onRetryFailed: fn(),
      onDiscardSession: fn(),
      onDiscardUserData: fn(),
    },
  },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByText("Nothing stored locally")).toBeVisible();
  },
};

export const LoadingSettings: Story = {
  args: {
    settings: undefined,
  },
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).getByText("Loading settings...")).toBeVisible();
  },
};
