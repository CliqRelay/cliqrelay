import type { Meta, StoryObj } from "@storybook/react-vite";

import { DndContext } from "@dnd-kit/core";
import { SortableContext } from "@dnd-kit/sortable";
import { expect, fn, userEvent, within } from "storybook/test";

import { StepGridCard } from "./step-grid-card";
import {
  TEST_IMAGE_URL,
  makeCanvasStep,
  makeInteractionStep,
  makeMediaAsset,
} from "@/test/fixtures/steps";

const meta = {
  title: "Editor/Steps/StepGridCard",
  component: StepGridCard,
  decorators: [
    (Story, { args }) => (
      <div className="w-72">
        <DndContext>
          <SortableContext items={[args.step.id]}>
            <Story />
          </SortableContext>
        </DndContext>
      </div>
    ),
  ],
  args: {
    step: makeInteractionStep({
      actionText: "Click the Save button",
      mediaAssets: [makeMediaAsset({ altText: "Save button screenshot", thumbnail: "dGh1bWI=" })],
    }),
    stepNumber: 1,
    selectedStepId: null,
    onOpen: fn(),
  },
} satisfies Meta<typeof StepGridCard>;

export default meta;
type Story = StoryObj<typeof meta>;

export const WithScreenshot: Story = {
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);

    await expect(
      canvas.getByRole("heading", { name: "Click the Save button" }),
    ).toBeInTheDocument();
    await expect(canvas.getByText("1")).toBeInTheDocument();

    const image = canvas.getByRole("img", { name: "Save button screenshot" });
    await expect(image).toHaveAttribute("src", TEST_IMAGE_URL);
    await expect(canvasElement.querySelector("img[aria-hidden]")?.getAttribute("src")).toContain(
      "dGh1bWI=",
    );
    await expect(
      image.compareDocumentPosition(
        canvas.getByRole("heading", { name: "Click the Save button" }),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();

    await userEvent.click(canvas.getByRole("button", { name: "Click the Save button" }));
    await expect(args.onOpen).toHaveBeenCalledWith("step-1");
  },
};

export const WithoutScreenshotCentresTitle: Story = {
  args: {
    step: makeInteractionStep({ actionText: "Click the Save button", mediaAssets: [] }),
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const heading = canvas.getByRole("heading", { name: "Click the Save button" });

    await expect(canvas.queryByText("No screenshot")).not.toBeInTheDocument();
    await expect(canvas.queryByRole("img")).not.toBeInTheDocument();
    await expect(heading.parentElement?.parentElement).toHaveClass("justify-center");
  },
};

export const CanvasStepShowsTitleOnly: Story = {
  args: {
    step: makeCanvasStep({ headingText: "Keep this in mind", bodyText: "Some body text." }),
    stepNumber: 2,
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await expect(canvas.getByRole("heading", { name: "Keep this in mind" })).toBeInTheDocument();
    await expect(canvas.queryByText("Some body text.")).not.toBeInTheDocument();
    await expect(canvas.queryByText("No screenshot")).not.toBeInTheDocument();
    await expect(canvas.queryByRole("img")).not.toBeInTheDocument();
  },
};

export const SelectedShowsRing: Story = {
  args: { selectedStepId: "step-1" },
  play: async ({ canvasElement }) => {
    const card = canvasElement.querySelector("[data-slot='card']");

    await expect(card).toHaveClass("ring-2");
  },
};
