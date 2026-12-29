import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fireEvent, within } from "storybook/test";

import type { GuideLogo as GuideLogoValue } from "@repo/data-commons";

import { GuideLogo } from "./guide-logo";

const faviconDataUri =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 100 100'%3E%3Ccircle cx='50' cy='50' r='40' fill='%236366f1'/%3E%3C/svg%3E";

const meta = {
  title: "Guides/GuideLogo",
  component: GuideLogo,
  args: {
    logo: null,
    className: "size-10",
    showEditAffordance: false,
  },
} satisfies Meta<typeof GuideLogo>;

export default meta;
type Story = StoryObj<typeof meta>;

export const FaviconLogo: Story = {
  args: { logo: { url: faviconDataUri } as GuideLogoValue },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const chip = await canvas.findByTestId("guide-logo");
    await expect(chip.querySelectorAll("img")[0]).toHaveAttribute("src", faviconDataUri);
  },
};

export const IconLogo: Story = {
  args: { logo: { icon: "Rocket", backgroundColor: "#abc123" } },
  play: async ({ canvasElement }) => {
    const chip = await within(canvasElement).findByTestId("guide-logo");
    await expect(chip).toHaveStyle({ backgroundColor: "rgb(171, 193, 35)" });
  },
};

export const MissingLogoFallsBack: Story = {
  play: async ({ canvasElement }) => {
    await expect(
      await within(canvasElement).findByTestId("guide-logo-fallback"),
    ).toBeInTheDocument();
  },
};

export const InvalidIconFallsBack: Story = {
  args: { logo: { icon: "NotARealIconXYZ", backgroundColor: "#abc123" } },
  play: async ({ canvasElement }) => {
    await expect(
      await within(canvasElement).findByTestId("guide-logo-fallback"),
    ).toBeInTheDocument();
  },
};

export const EditableIconLogoShowsPencilBadge: Story = {
  args: {
    logo: { icon: "Rocket", backgroundColor: "#abc123" },
    showEditAffordance: true,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId("guide-logo")).toBeInTheDocument();
    const badge = await canvas.findByTestId("guide-logo-edit-badge");
    await expect(badge).toBeInTheDocument();
    await expect(badge).toHaveAttribute("aria-hidden", "true");
  },
};

export const EditableMissingLogoShowsPencilBadge: Story = {
  args: { showEditAffordance: true },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId("guide-logo-fallback")).toBeInTheDocument();
    await expect(await canvas.findByTestId("guide-logo-edit-badge")).toBeInTheDocument();
  },
};

export const ViewModeHidesPencilBadge: Story = {
  args: {
    logo: { icon: "Rocket", backgroundColor: "#abc123" },
    showEditAffordance: false,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId("guide-logo")).toBeInTheDocument();
    await expect(canvas.queryByTestId("guide-logo-edit-badge")).not.toBeInTheDocument();
  },
};

export const ImageErrorFallsBack: Story = {
  args: {
    logo: { url: faviconDataUri } as GuideLogoValue,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const chip = await canvas.findByTestId("guide-logo");
    const image = chip.querySelector("img");
    await expect(image).not.toBeNull();
    fireEvent.error(image as Element);
    await expect(await canvas.findByTestId("guide-logo-fallback")).toBeInTheDocument();
  },
};
