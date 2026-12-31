import { useState } from "react";

import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, screen, userEvent, waitFor, within } from "storybook/test";

import type { Step } from "@repo/api-client";

import { StepsViewToggle } from "../widgets/steps-view-toggle";
import { GuideWorkflowTimeline } from "./guide-workflow-timeline";
import type { StepTypeOption, StepsViewMode } from "@/models";
import { useEditorStore } from "@/stores";
import { makeCanvasStep, makeInteractionStep } from "@/test/fixtures/steps";

const initialSteps: Step[] = [
  makeCanvasStep({ headingText: "First tip" }, { id: "step-1", sortOrder: "a0" }),
  makeCanvasStep(
    { type: "callout", headingText: "Second callout" },
    { id: "step-2", sortOrder: "a1" },
  ),
  makeInteractionStep({ id: "step-3", sortOrder: "a2", actionText: "Third step" }),
];

type HarnessProps = {
  initialSelectedStepId: string | null;
  viewMode: StepsViewMode;
  steps?: Step[];
  onSelectStep: (stepId: string | null) => void;
  onUpdateStep: (stepId: string, updates: Record<string, unknown>) => void;
  onReorderSteps: (
    targetStepId: string,
    prevStepId: string | null,
    nextStepId: string | null,
  ) => void;
  onAddStepWithType: (type: StepTypeOption) => void;
  onAddStepBeforeWithType: (stepId: string, type: StepTypeOption) => void;
  onDeleteStep: (stepId: string) => void;
};

function TimelineHarness({
  initialSelectedStepId,
  viewMode,
  steps: initialHarnessSteps,
  onSelectStep,
  onUpdateStep,
  onReorderSteps,
  onAddStepWithType,
  onAddStepBeforeWithType,
  onDeleteStep,
}: HarnessProps) {
  const [steps, setSteps] = useState(initialHarnessSteps ?? initialSteps);
  const [selectedStepId, setSelectedStepId] = useState(initialSelectedStepId);

  return (
    <>
      <button type="button">Outside the timeline</button>
      <GuideWorkflowTimeline
        steps={steps}
        viewMode={viewMode}
        onReorderSteps={onReorderSteps}
        onAddStepWithType={onAddStepWithType}
        onAddStepBeforeWithType={onAddStepBeforeWithType}
        onDeleteStep={onDeleteStep}
        selectedStepId={selectedStepId}
        onSelectStep={(stepId) => {
          setSelectedStepId(stepId);
          onSelectStep(stepId);
        }}
        onUpdateStep={(stepId, updates) => {
          setSteps((all) => all.map((s) => (s.id === stepId ? ({ ...s, ...updates } as Step) : s)));
          onUpdateStep(stepId, updates);
        }}
      />
    </>
  );
}

const meta = {
  title: "Editor/Guides/GuideWorkflowTimeline",
  component: TimelineHarness,
  args: {
    initialSelectedStepId: null,
    viewMode: "list",
    onSelectStep: fn(),
    onUpdateStep: fn(),
    onReorderSteps: fn(),
    onAddStepWithType: fn(),
    onAddStepBeforeWithType: fn(),
    onDeleteStep: fn(),
  },
  beforeEach: () => {
    useEditorStore.getState().reset();

    return () => {
      useEditorStore.getState().reset();
    };
  },
} satisfies Meta<typeof TimelineHarness>;

export default meta;
type Story = StoryObj<typeof meta>;

export const RendersAllStepKinds: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getAllByRole("alert")).toHaveLength(2);
    await expect(canvas.getByRole("heading", { name: "Third step" })).toBeInTheDocument();
    await expect(canvas.getByText("1")).toBeInTheDocument();
  },
};

export const ClickOutsideDeselects: Story = {
  args: { initialSelectedStepId: "step-1" },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByRole("combobox")).toBeInTheDocument();

    await userEvent.click(canvas.getByRole("button", { name: "Outside the timeline" }));
    await expect(args.onSelectStep).toHaveBeenCalledWith(null);
    await expect(canvas.queryByRole("combobox")).not.toBeInTheDocument();
  },
};

export const ChangingCanvasTypeKeepsSelection: Story = {
  args: { initialSelectedStepId: "step-1" },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("combobox"));
    await userEvent.click(await screen.findByRole("option", { name: "Alert" }));

    await expect(args.onUpdateStep).toHaveBeenCalledWith("step-1", {
      canvasContent: expect.objectContaining({ type: "alert" }),
    });
    await expect(args.onSelectStep).not.toHaveBeenCalled();
    await expect(await canvas.findByRole("combobox")).toHaveTextContent("Alert");
    await expect(canvas.getAllByRole("alert")[0]).toHaveClass("border-red-500");
  },
};

export const ActionsMenuKeepsSelection: Story = {
  args: { initialSelectedStepId: "step-1" },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getAllByRole("button", { name: "Step actions" })[0]);
    await expect(await screen.findByRole("menu")).toBeInTheDocument();
    await userEvent.keyboard("{Escape}");
    await expect(args.onSelectStep).not.toHaveBeenCalled();
    await expect(await canvas.findByRole("combobox")).toBeInTheDocument();
  },
};

export const DefaultsToListView: Story = {
  play: async ({ canvasElement }) => {
    await expect(canvasElement.querySelector("[data-steps-view='list']")).toBeInTheDocument();
  },
};

export const GridViewRendersMiniCardsWithoutForms: Story = {
  args: { viewMode: "grid" },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await expect(canvasElement.querySelector("[data-steps-view='grid']")).toBeInTheDocument();
    await expect(canvas.getByRole("heading", { name: "First tip" })).toBeInTheDocument();
    await expect(canvas.getByRole("heading", { name: "Third step" })).toBeInTheDocument();
    await expect(canvas.queryByText("No screenshot")).not.toBeInTheDocument();
    await expect(canvas.queryByRole("combobox")).not.toBeInTheDocument();
  },
};

export const GridMiniCardClickOpensEditDialogAndClickAwayClosesToGrid: Story = {
  args: {
    viewMode: "grid",
    steps: [makeInteractionStep({ id: "step-1", actionText: "Third step" })],
  },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);

    await userEvent.click(canvas.getByRole("button", { name: "Third step" }));

    const dialog = await screen.findByRole("dialog", { name: "Third step" });
    const actionTextInput = within(dialog).getByPlaceholderText("e.g., Submit button, Email field");
    await waitFor(() => expect(actionTextInput).toBeVisible(), { timeout: 3000 });

    await userEvent.type(actionTextInput, " updated");

    const overlay = document.querySelector("[data-slot='dialog-overlay']");
    expect(overlay).toBeInTheDocument();

    await userEvent.pointer({
      keys: "[MouseLeft]",
      coords: { clientX: 5, clientY: 5 },
      target: overlay as HTMLElement,
    });

    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    await expect(canvasElement.querySelector("[data-steps-view='grid']")).toBeInTheDocument();
    await expect(args.onSelectStep).toHaveBeenCalledWith(null);
    await expect(args.onUpdateStep).toHaveBeenCalledWith(
      "step-1",
      expect.objectContaining({
        actionText: expect.stringContaining("updated"),
      }),
    );
  },
};

export const GridKeyboardReorderMovesTheStep: Story = {
  args: {
    viewMode: "grid",
    steps: [
      makeInteractionStep({ id: "step-1", sortOrder: "a0", actionText: "First step" }),
      makeInteractionStep({ id: "step-2", sortOrder: "a1", actionText: "Second step" }),
      makeInteractionStep({ id: "step-3", sortOrder: "a2", actionText: "Third step" }),
    ],
  },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    const handle = canvas.getByRole("button", { name: "Reorder step 1" });

    handle.focus();
    await userEvent.keyboard(" ");
    await userEvent.keyboard("{ArrowRight}");
    await userEvent.keyboard(" ");

    await waitFor(() =>
      expect(args.onReorderSteps).toHaveBeenCalledWith("step-1", "step-2", "step-3"),
    );
  },
};

export const GridShowsOnlyTheBottomAddStepDock: Story = {
  args: { viewMode: "grid" },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await expect(canvas.getAllByRole("button", { name: "Add Step" })).toHaveLength(1);
  },
};

export const ListShowsPerStepAddStepDocks: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await expect(canvas.getAllByRole("button", { name: "Add Step" })).toHaveLength(4);
  },
};

export const GridDialogDeleteClosesAndReturnsToGrid: Story = {
  args: {
    viewMode: "grid",
    steps: [makeInteractionStep({ id: "step-1", actionText: "Third step" })],
  },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);

    await userEvent.click(canvas.getByRole("button", { name: "Third step" }));

    const dialog = await screen.findByRole("dialog", { name: "Third step" });
    await userEvent.click(within(dialog).getByRole("button", { name: "Step actions" }));

    const menu = within(await screen.findByRole("menu"));
    await userEvent.click(menu.getByRole("menuitem", { name: /Delete/ }));

    await expect(args.onDeleteStep).toHaveBeenCalledWith("step-1");
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    await expect(canvasElement.querySelector("[data-steps-view='grid']")).toBeInTheDocument();
  },
};

export const GridInsertAffordanceAddsStepBeforeCard: Story = {
  args: { viewMode: "grid" },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);

    await expect(canvas.getAllByRole("button", { name: /Add step before/ })).toHaveLength(3);

    await userEvent.click(canvas.getByRole("button", { name: /Add step before First tip/ }));
    await userEvent.click(await screen.findByRole("button", { name: /browser interaction/ }));

    await expect(args.onAddStepBeforeWithType).toHaveBeenCalledWith("step-1", "step");
  },
};

export const GridDialogStateClearsWhenSwitchingToListAndBack: Story = {
  args: {
    steps: [makeInteractionStep({ id: "step-1", actionText: "Third step" })],
  },
  render: function Render(args) {
    const viewMode = useEditorStore((state) => state.stepsViewMode);
    const setStepsViewMode = useEditorStore((state) => state.setStepsViewMode);
    const [selectedStepId, setSelectedStepId] = useState<string | null>(null);

    return (
      <>
        <StepsViewToggle value={viewMode} onValueChange={setStepsViewMode} />
        <GuideWorkflowTimeline
          steps={args.steps ?? []}
          viewMode={viewMode}
          selectedStepId={selectedStepId}
          onSelectStep={setSelectedStepId}
        />
      </>
    );
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await userEvent.click(canvas.getByRole("button", { name: "Grid view" }));
    await waitFor(() =>
      expect(canvasElement.querySelector("[data-steps-view='grid']")).toBeInTheDocument(),
    );

    await userEvent.click(canvas.getByRole("button", { name: "Third step" }));
    await expect(await screen.findByRole("dialog", { name: "Third step" })).toBeInTheDocument();

    // Behind the modal the toggle is aria-hidden, so query it directly.
    canvasElement.querySelector<HTMLButtonElement>('button[aria-label="List view"]')?.click();
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    await expect(canvasElement.querySelector("[data-steps-view='list']")).toBeInTheDocument();

    await userEvent.click(canvas.getByRole("button", { name: "Grid view" }));
    await waitFor(() =>
      expect(canvasElement.querySelector("[data-steps-view='grid']")).toBeInTheDocument(),
    );
    await expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  },
};
