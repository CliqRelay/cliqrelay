import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, screen, userEvent, within } from "storybook/test";

import type { Guide } from "@repo/api-client";

import { GuideHeader } from "./guide-header";

const guide: Guide = {
  id: "guide-1",
  title: "Test guide",
  description: "A guide used in stories",
  status: "draft",
  visibility: "private",
  creatorId: null,
  creator: null,
  durationSeconds: 0,
  isStarred: false,
  teamId: "team-1",
  createdAt: "2026-01-01T00:00:00.000Z",
  updatedAt: "2026-01-01T00:00:00.000Z",
  metadata: { logo: { icon: "Rocket", backgroundColor: "#abc123" } },
};

const meta = {
  title: "Editor/Guides/GuideHeader",
  component: GuideHeader,
  args: {
    guide,
    isEditMode: true,
    stepCount: 3,
    stepDomains: [],
    onUpdateGuide: fn(),
  },
} satisfies Meta<typeof GuideHeader>;

export default meta;
type Story = StoryObj<typeof meta>;

export const EditModeShowsPencilBadge: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId("guide-logo-edit-badge")).toBeInTheDocument();
    await expect(canvas.getByRole("button", { name: "Edit guide logo" })).toBeInTheDocument();
  },
};

export const EditModeBadgeClickOpensLogoEditor: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const badge = await canvas.findByTestId("guide-logo-edit-badge");

    await userEvent.click(badge);

    await expect(await screen.findByRole("dialog")).toBeInTheDocument();
    await expect(
      screen.getByText("Choose a website favicon or an icon for this guide."),
    ).toBeInTheDocument();
  },
};

export const ViewModeHidesPencilBadge: Story = {
  args: { isEditMode: false, onUpdateGuide: undefined },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId("guide-logo")).toBeInTheDocument();
    await expect(canvas.queryByTestId("guide-logo-edit-badge")).not.toBeInTheDocument();
    await expect(canvas.queryByRole("button", { name: "Edit guide logo" })).not.toBeInTheDocument();
  },
};

export const EditModeWithoutUpdateHandlerHidesPencilBadge: Story = {
  args: { isEditMode: true, onUpdateGuide: undefined },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId("guide-logo")).toBeInTheDocument();
    await expect(canvas.queryByTestId("guide-logo-edit-badge")).not.toBeInTheDocument();
    await expect(canvas.queryByRole("button", { name: "Edit guide logo" })).not.toBeInTheDocument();
  },
};
