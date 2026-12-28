import { useState } from "react";

import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, screen, userEvent, within } from "storybook/test";

import { GuideDomainChips } from "./guide-domain-chips";
import type { FaviconProbe } from "@/hooks/useGuideDomains";

const meta = {
  title: "Editor/Guides/GuideDomainChips",
  component: GuideDomainChips,
  args: {
    metadata: null,
    stepDomains: [],
    isEditMode: true,
    faviconServiceUrl: "https://invalid.example/{hostname}",
    onSaveMetadata: fn(),
  },
} satisfies Meta<typeof GuideDomainChips>;

export default meta;
type Story = StoryObj<typeof meta>;

const probeSucceeds: FaviconProbe = async (hostname) => hostname !== "missing.dev";

function Harness({
  initialMetadata,
  stepDomains = [],
  isEditMode = true,
  probeFavicon = probeSucceeds,
  onSaveMetadata,
  failSave = false,
}: {
  initialMetadata: Record<string, unknown> | null;
  stepDomains?: string[];
  isEditMode?: boolean;
  probeFavicon?: FaviconProbe;
  onSaveMetadata?: (metadata: Record<string, unknown>) => Promise<void> | void;
  failSave?: boolean;
}) {
  const [metadata, setMetadata] = useState<Record<string, unknown> | null>(initialMetadata);
  const handleSave = async (nextMetadata: Record<string, unknown>): Promise<void> => {
    await onSaveMetadata?.(nextMetadata);
    if (failSave) {
      throw new Error("offline");
    }
    setMetadata(nextMetadata);
  };
  return (
    <GuideDomainChips
      metadata={metadata}
      stepDomains={stepDomains}
      isEditMode={isEditMode}
      faviconServiceUrl="https://invalid.example/{hostname}"
      probeFavicon={probeFavicon}
      onSaveMetadata={handleSave}
    />
  );
}

export const ViewModeShowsDomainsReadOnly: Story = {
  render: () => (
    <Harness
      isEditMode={false}
      initialMetadata={{ domains: ["angular.dev"] }}
      stepDomains={["react.dev"]}
    />
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("React")).toBeInTheDocument();
    await expect(canvas.getByText("Angular")).toBeInTheDocument();
    await expect(canvas.queryByLabelText("Add domain")).not.toBeInTheDocument();
    await expect(canvas.queryByRole("button", { name: /Remove/ })).not.toBeInTheDocument();
  },
};

export const TypingShowsDropdownAndKeepsFocus: Story = {
  render: () => <Harness initialMetadata={null} />,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const input = canvas.getByLabelText("Add domain");
    await userEvent.click(input);
    await userEvent.type(input, "react.dev");
    await expect(
      await screen.findByRole("button", { name: /React react\.dev/ }),
    ).toBeInTheDocument();
    await expect(input).toHaveFocus();
    await userEvent.type(input, "s");
    await expect(input).toHaveFocus();
    await expect(input).toHaveValue("react.devs");
  },
};

export const ClickingDropdownAddsDomain: Story = {
  args: { onSaveMetadata: fn() },
  render: ({ onSaveMetadata }) => (
    <Harness initialMetadata={null} onSaveMetadata={onSaveMetadata} />
  ),
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    const input = canvas.getByLabelText("Add domain");
    await userEvent.click(input);
    await userEvent.type(input, "react.dev");
    await userEvent.click(await screen.findByRole("button", { name: /React react\.dev/ }));
    await expect(args.onSaveMetadata).toHaveBeenCalledWith({
      domains: ["react.dev"],
      excludedDomains: [],
    });
    await expect(await canvas.findByText("React")).toBeInTheDocument();
  },
};

export const EnterAddsDomainOnProbeSuccess: Story = {
  args: { onSaveMetadata: fn() },
  render: ({ onSaveMetadata }) => (
    <Harness initialMetadata={null} onSaveMetadata={onSaveMetadata} />
  ),
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    const input = canvas.getByLabelText("Add domain");
    await userEvent.click(input);
    await userEvent.type(input, "react.dev");
    await screen.findByRole("button", { name: /React react\.dev/ });
    await userEvent.keyboard("{Enter}");
    await expect(args.onSaveMetadata).toHaveBeenCalledWith({
      domains: ["react.dev"],
      excludedDomains: [],
    });
    await expect(await canvas.findByText("React")).toBeInTheDocument();
    await expect(input).toHaveValue("");
  },
};

export const InvalidSyntaxAddsNothing: Story = {
  args: { onSaveMetadata: fn() },
  render: ({ onSaveMetadata }) => (
    <Harness initialMetadata={null} onSaveMetadata={onSaveMetadata} />
  ),
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    const input = canvas.getByLabelText("Add domain");
    await userEvent.click(input);
    await userEvent.type(input, "not a domain");
    await userEvent.keyboard("{Enter}");
    await expect(await canvas.findByRole("alert")).toHaveTextContent(/valid domain/i);
    await expect(args.onSaveMetadata).not.toHaveBeenCalled();
  },
};

export const FaviconNotFoundAddsNothing: Story = {
  args: { onSaveMetadata: fn() },
  render: ({ onSaveMetadata }) => (
    <Harness initialMetadata={null} onSaveMetadata={onSaveMetadata} />
  ),
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    const input = canvas.getByLabelText("Add domain");
    await userEvent.click(input);
    await userEvent.type(input, "missing.dev");
    await userEvent.keyboard("{Enter}");
    await expect(await canvas.findByRole("alert")).toHaveTextContent(/No favicon/);
    await expect(args.onSaveMetadata).not.toHaveBeenCalled();
    await expect(
      screen.queryByRole("button", { name: /Missing missing\.dev/ }),
    ).not.toBeInTheDocument();
  },
};

export const RemovingManualDomainPersists: Story = {
  args: { onSaveMetadata: fn() },
  render: ({ onSaveMetadata }) => (
    <Harness initialMetadata={{ domains: ["react.dev"] }} onSaveMetadata={onSaveMetadata} />
  ),
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { name: "Remove React" }));
    await expect(args.onSaveMetadata).toHaveBeenCalledWith({ domains: [], excludedDomains: [] });
    await expect(canvas.queryByText("React")).not.toBeInTheDocument();
  },
};

export const RemovingDerivedDomainAddsTombstone: Story = {
  args: { onSaveMetadata: fn() },
  render: ({ onSaveMetadata }) => (
    <Harness initialMetadata={null} stepDomains={["react.dev"]} onSaveMetadata={onSaveMetadata} />
  ),
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { name: "Remove React" }));
    await expect(args.onSaveMetadata).toHaveBeenCalledWith({
      domains: [],
      excludedDomains: ["react.dev"],
    });
    await expect(canvas.queryByText("React")).not.toBeInTheDocument();
  },
};

export const RemovingDomainPresentInBothLayersPersistsBoth: Story = {
  args: { onSaveMetadata: fn() },
  render: ({ onSaveMetadata }) => (
    <Harness
      initialMetadata={{ domains: ["react.dev"] }}
      stepDomains={["react.dev"]}
      onSaveMetadata={onSaveMetadata}
    />
  ),
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getAllByText("React")).toHaveLength(1);
    await userEvent.click(canvas.getByRole("button", { name: "Remove React" }));
    await expect(args.onSaveMetadata).toHaveBeenCalledWith({
      domains: [],
      excludedDomains: ["react.dev"],
    });
    await expect(canvas.queryByText("React")).not.toBeInTheDocument();
  },
};

export const ReaddingTombstonedDomainClearsTombstone: Story = {
  args: { onSaveMetadata: fn() },
  render: ({ onSaveMetadata }) => (
    <Harness
      initialMetadata={{ excludedDomains: ["vuejs.org"] }}
      stepDomains={["vuejs.org"]}
      onSaveMetadata={onSaveMetadata}
    />
  ),
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.queryByText("Vuejs")).not.toBeInTheDocument();
    const input = canvas.getByLabelText("Add domain");
    await userEvent.click(input);
    await userEvent.type(input, "vuejs.org");
    await screen.findByRole("button", { name: /Vuejs vuejs\.org/ });
    await userEvent.keyboard("{Enter}");
    await expect(args.onSaveMetadata).toHaveBeenCalledWith({
      domains: ["vuejs.org"],
      excludedDomains: [],
    });
    await expect(await canvas.findByText("Vuejs")).toBeInTheDocument();
  },
};

export const RemovalIsOptimisticWhileSaveIsPending: Story = {
  render: () => (
    <GuideDomainChips
      metadata={{ domains: ["react.dev"] }}
      stepDomains={[]}
      isEditMode
      faviconServiceUrl="https://invalid.example/{hostname}"
      probeFavicon={probeSucceeds}
      onSaveMetadata={() => new Promise<void>(() => undefined)}
    />
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { name: "Remove React" }));
    await expect(canvas.queryByText("React")).not.toBeInTheDocument();
  },
};

export const RemoveButtonsDisabledWhileSaveIsPending: Story = {
  args: { onSaveMetadata: fn(() => new Promise<void>(() => undefined)) },
  render: ({ onSaveMetadata }) => (
    <GuideDomainChips
      metadata={{ domains: ["react.dev", "angular.dev"] }}
      stepDomains={[]}
      isEditMode
      faviconServiceUrl="https://invalid.example/{hostname}"
      probeFavicon={probeSucceeds}
      onSaveMetadata={onSaveMetadata}
    />
  ),
  play: async ({ args, canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { name: "Remove React" }));
    await expect(canvas.queryByText("React")).not.toBeInTheDocument();
    await expect(canvas.getByRole("button", { name: "Remove Angular" })).toBeDisabled();
    await expect(args.onSaveMetadata).toHaveBeenCalledTimes(1);
    await expect(args.onSaveMetadata).toHaveBeenCalledWith({
      domains: ["angular.dev"],
      excludedDomains: [],
    });
  },
};

export const AdditionIsOptimisticWhileSaveIsPending: Story = {
  render: () => (
    <GuideDomainChips
      metadata={null}
      stepDomains={[]}
      isEditMode
      faviconServiceUrl="https://invalid.example/{hostname}"
      probeFavicon={probeSucceeds}
      onSaveMetadata={() => new Promise<void>(() => undefined)}
    />
  ),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const input = canvas.getByLabelText("Add domain");
    await userEvent.click(input);
    await userEvent.type(input, "react.dev");
    await screen.findByRole("button", { name: /React react\.dev/ });
    await userEvent.keyboard("{Enter}");
    await expect(canvas.getByText("React")).toBeInTheDocument();
    await expect(input).toHaveValue("");
  },
};

export const FailedSaveLeavesChipInPlace: Story = {
  render: () => <Harness initialMetadata={null} stepDomains={["react.dev"]} failSave />,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { name: "Remove React" }));
    await expect(await canvas.findByRole("alert")).toHaveTextContent(/Failed to save/);
    await expect(canvas.getByText("React")).toBeInTheDocument();
  },
};
