import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, within } from "storybook/test";

import { GuideWorkflowEditMode } from "./guide-workflow-edit-mode";
import { makeInteractionStep } from "@/test/fixtures/steps";

const meta = {
  title: "Editor/Guides/GuideWorkflowEditMode",
  component: GuideWorkflowEditMode,
  args: {
    steps: [makeInteractionStep({ id: "step-1", actionText: "Third step" })],
    viewMode: "list",
    stepsLoading: false,
    hasNextPage: false,
    isFetchingNextPage: false,
    onLoadMore: fn(),
    selectedStepId: null,
    onSelectStep: fn(),
    onUpdateStep: fn(),
    onAddStepWithType: fn(),
    onAddStepBeforeWithType: fn(),
    onDeleteStep: fn(),
    onDuplicateStep: fn(),
    onReplaceStepMedia: fn(),
    replacingStepIds: [],
    onReorderSteps: fn(),
  },
} satisfies Meta<typeof GuideWorkflowEditMode>;

export default meta;
type Story = StoryObj<typeof meta>;

export const PassesGridViewToTimeline: Story = {
  args: { viewMode: "grid" },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await expect(canvasElement.querySelector("[data-steps-view='grid']")).toBeInTheDocument();
    await expect(canvas.getByRole("heading", { name: "Third step" })).toBeInTheDocument();
  },
};

export const ShowsEmptyStateWithoutSteps: Story = {
  args: { steps: [] },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await expect(canvas.getByRole("heading", { name: "No steps yet" })).toBeInTheDocument();
    await expect(canvas.getByRole("button", { name: "Add Step" })).toBeInTheDocument();
  },
};
