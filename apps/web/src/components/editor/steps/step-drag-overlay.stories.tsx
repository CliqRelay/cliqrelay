import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, within } from "storybook/test";

import { StepDragOverlay } from "./step-drag-overlay";
import {
  TEST_IMAGE_URL,
  makeCanvasStep,
  makeInteractionStep,
  makeMediaAsset,
} from "@/test/fixtures/steps";

const meta = {
  title: "Editor/Steps/StepDragOverlay",
  component: StepDragOverlay,
  args: {
    step: makeInteractionStep({
      actionText: "Click the Save button",
      mediaAssets: [makeMediaAsset({ altText: "Save button screenshot" })],
    }),
    stepNumber: 1,
  },
} satisfies Meta<typeof StepDragOverlay>;

export default meta;
type Story = StoryObj<typeof meta>;

export const ListLayoutShowsBadgeAndTitle: Story = {
  args: { stepNumber: 3 },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await expect(canvas.getByText("3")).toBeInTheDocument();
    await expect(
      canvas.getByRole("heading", { name: "Click the Save button" }),
    ).toBeInTheDocument();
    await expect(canvas.queryByRole("img")).not.toBeInTheDocument();
  },
};

export const GridLayoutShowsMiniCardWithScreenshot: Story = {
  args: { viewMode: "grid" },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await expect(canvas.getByRole("img", { name: "Save button screenshot" })).toHaveAttribute(
      "src",
      TEST_IMAGE_URL,
    );
    await expect(
      canvas.getByRole("heading", { name: "Click the Save button" }),
    ).toBeInTheDocument();
  },
};

export const GridLayoutCanvasShowsTitleOnly: Story = {
  args: {
    viewMode: "grid",
    step: makeCanvasStep({ headingText: "Keep this in mind" }),
    stepNumber: 2,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await expect(canvas.getByRole("heading", { name: "Keep this in mind" })).toBeInTheDocument();
    await expect(canvas.queryByRole("img")).not.toBeInTheDocument();
  },
};
