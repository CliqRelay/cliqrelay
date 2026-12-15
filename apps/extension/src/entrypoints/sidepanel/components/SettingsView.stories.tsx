import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, userEvent, within } from "storybook/test";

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
    await expect(canvas.getByText("Local sync")).toBeVisible();
    await expect(canvas.getByText("Synced")).toBeVisible();
    await expect(canvas.getAllByText("Smart Blur").length).toBeGreaterThan(0);
    await expect(
      canvas.getByText(
        "Blur email addresses, phone numbers, and API keys on pages and in captures.",
      ),
    ).toBeVisible();
    await expect(canvas.getByText("Presets")).toBeVisible();
    await expect(canvas.getByText("3 of 3 on")).toBeVisible();
    await expect(canvas.getByText("Blur email addresses on pages and in captures.")).toBeVisible();
  },
};

export const SmartBlurActive: Story = {
  args: {
    settings: {
      smartBlur: {
        enabled: true,
        presets: { emailAddresses: true, phoneNumbers: false, apiKeys: true },
      },
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Active")).toBeVisible();
    await expect(canvas.getByText("2 of 3 on")).toBeVisible();
    await expect(canvas.getByText("Blur API keys on pages and in captures.")).toBeVisible();
  },
};

export const SmartBlurToggle: Story = {
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("switch", { name: "Smart Blur" }));
    await expect(args.onUpdate).toHaveBeenCalledWith({
      smartBlur: {
        enabled: true,
        presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
      },
    });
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
