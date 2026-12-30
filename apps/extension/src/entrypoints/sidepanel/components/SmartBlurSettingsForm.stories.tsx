import { useState } from "react";

import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, userEvent, within } from "storybook/test";

import { SmartBlurSettingsForm } from "./SmartBlurSettingsForm";
import type { SmartBlurSettings } from "@/models";
import { defaultSmartBlurSettings } from "@/models";

const meta = {
  title: "Sidepanel/SmartBlurSettingsForm",
  component: SmartBlurSettingsForm,
  args: {
    settings: defaultSmartBlurSettings,
    onUpdate: fn(async () => {}),
  },
} satisfies Meta<typeof SmartBlurSettingsForm>;

export default meta;
type Story = StoryObj<typeof meta>;

function ControlledForm({
  initial,
  onUpdate,
}: {
  initial: SmartBlurSettings;
  onUpdate: (settings: SmartBlurSettings) => Promise<unknown>;
}) {
  const [settings, setSettings] = useState(initial);
  return (
    <SmartBlurSettingsForm
      settings={settings}
      onUpdate={async (next) => {
        await onUpdate(next);
        setSettings(next);
      }}
    />
  );
}

export const Default: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Configure Smart Blur presets")).toBeVisible();
    await expect(canvas.getByRole("switch", { name: "Smart Blur" })).toBeVisible();
    await expect(canvas.getByRole("switch", { name: "Email addresses" })).toBeVisible();
    await expect(canvas.queryByText("Active")).toBeNull();
  },
};

export const SettingsVariant: Story = {
  args: {
    variant: "settings",
    settings: {
      enabled: true,
      presets: { emailAddresses: true, phoneNumbers: true, apiKeys: false },
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Presets")).toBeVisible();
    await expect(canvas.getByText("2 of 3 on")).toBeVisible();
    await expect(canvas.getByText("Blur phone numbers on pages and in captures.")).toBeVisible();
    await expect(canvas.getByText("Active")).toBeVisible();
    await expect(canvas.queryByText("Configure Smart Blur presets")).toBeNull();
  },
};

export const MasterToggleCallsOnUpdate: Story = {
  args: {
    onUpdate: fn(async () => {}),
  },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("switch", { name: "Smart Blur" }));
    await expect(args.onUpdate).toHaveBeenCalledWith({
      enabled: true,
      presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
    });
  },
};

export const PresetToggleCallsOnUpdate: Story = {
  args: {
    onUpdate: fn(async () => {}),
  },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("switch", { name: "Phone numbers" }));
    await expect(args.onUpdate).toHaveBeenCalledWith({
      enabled: false,
      presets: { emailAddresses: true, phoneNumbers: false, apiKeys: true },
    });
  },
};

export const ActiveBadgeOnlyWhenEnabledWithPreset: Story = {
  args: {
    settings: {
      enabled: true,
      presets: { emailAddresses: true, phoneNumbers: true, apiKeys: true },
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Active")).toBeVisible();
  },
};

export const EnabledWithNoPresetsShowsWarning: Story = {
  args: {
    settings: {
      enabled: true,
      presets: { emailAddresses: false, phoneNumbers: false, apiKeys: false },
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.queryByText("Active")).toBeNull();
    await expect(
      canvas.getByText(
        "Enabled with no presets — automatic blur is off, but manual picking still works.",
      ),
    ).toBeVisible();
  },
};

export const LoadingState: Story = {
  args: {
    settings: undefined,
    isLoading: true,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Loading settings…")).toBeVisible();
    await expect(canvas.getByRole("switch", { name: "Smart Blur" })).toBeDisabled();
  },
};

export const LoadFailureWithRetry: Story = {
  args: {
    settings: undefined,
    isLoading: false,
    loadError: "Failed to load settings.",
    onRetryLoad: fn(),
  },
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByRole("alert")).toBeVisible();
    await userEvent.click(canvas.getByRole("button", { name: "Retry" }));
    await expect(args.onRetryLoad).toHaveBeenCalledTimes(1);
  },
};

export const LockedWhilePending: Story = {
  render: () => (
    <ControlledForm initial={defaultSmartBlurSettings} onUpdate={() => new Promise(() => {})} />
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("switch", { name: "Smart Blur" }));
    await expect(canvas.getByRole("switch", { name: "Smart Blur" })).toBeDisabled();
    await expect(canvas.getByRole("switch", { name: "Email addresses" })).toBeDisabled();
  },
};

export const FailureRollsBackAndRetryResends: Story = {
  render: () => {
    const onUpdate = fn(async () => {
      throw new Error("Save failed");
    });
    return <ControlledForm initial={defaultSmartBlurSettings} onUpdate={onUpdate} />;
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const master = canvas.getByRole("switch", { name: "Smart Blur" });
    await userEvent.click(master);
    await expect(canvas.getByRole("alert")).toBeVisible();
    await expect(canvas.getByText("Save failed")).toBeVisible();
    await expect(master).not.toBeChecked();

    await userEvent.click(canvas.getByRole("button", { name: "Retry" }));
    await expect(canvas.getByRole("alert")).toBeVisible();
  },
};
