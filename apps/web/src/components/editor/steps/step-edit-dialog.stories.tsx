import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, screen, userEvent, waitFor, within } from "storybook/test";

import { StepEditDialog } from "./step-edit-dialog";
import { makeCanvasStep, makeInteractionStep } from "@/test/fixtures/steps";

const meta = {
  title: "Editor/Steps/StepEditDialog",
  component: StepEditDialog,
  args: {
    step: makeInteractionStep(),
    stepNumber: 1,
    open: true,
    onOpenChange: fn(),
    onUpdateStep: fn(),
    onDeleteStep: fn(),
    onDuplicateStep: fn(),
    onReplaceMedia: fn(),
    isReplacing: false,
  },
} satisfies Meta<typeof StepEditDialog>;

export default meta;
type Story = StoryObj<typeof meta>;

async function openActionsMenu(dialog: HTMLElement) {
  await userEvent.click(within(dialog).getByRole("button", { name: "Step actions" }));
  return within(await screen.findByRole("menu"));
}

export const ShowsFullEditorWithoutGripOrAnchor: Story = {
  play: async () => {
    const dialog = await screen.findByRole("dialog", { name: "Click the Save button" });
    const input = within(dialog).getByPlaceholderText("e.g., Submit button, Email field");

    await waitFor(() => expect(input).toBeVisible(), { timeout: 3000 });
    await expect(dialog.querySelector("[aria-roledescription='sortable']")).not.toBeInTheDocument();
    await expect(document.getElementById("step-step-1")).not.toBeInTheDocument();
  },
};

export const OpenDoesNotAutofocusFirstField: Story = {
  play: async () => {
    const dialog = await screen.findByRole("dialog", { name: "Click the Save button" });
    const input = within(dialog).getByPlaceholderText("e.g., Submit button, Email field");

    await waitFor(() => expect(input).toBeVisible(), { timeout: 3000 });
    await expect(input).not.toHaveFocus();
    await expect(dialog).toHaveFocus();
  },
};

export const EscapeClosesDialog: Story = {
  play: async ({ args }) => {
    await screen.findByRole("dialog", { name: "Click the Save button" });

    await userEvent.keyboard("{Escape}");

    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
};

export const DeleteCallsBackWithStepId: Story = {
  play: async ({ args }) => {
    const dialog = await screen.findByRole("dialog", { name: "Click the Save button" });
    const menu = await openActionsMenu(dialog);

    await userEvent.click(menu.getByRole("menuitem", { name: /Delete/ }));

    await expect(args.onDeleteStep).toHaveBeenCalledWith("step-1");
  },
};

export const DuplicateCallsBackWithStepId: Story = {
  play: async ({ args }) => {
    const dialog = await screen.findByRole("dialog", { name: "Click the Save button" });
    const menu = await openActionsMenu(dialog);

    await userEvent.click(menu.getByRole("menuitem", { name: /Duplicate/ }));

    await expect(args.onDuplicateStep).toHaveBeenCalledWith("step-1");
  },
};

export const CanvasStepShowsCanvasForm: Story = {
  args: {
    step: makeCanvasStep({ headingText: "Keep this in mind" }),
    stepNumber: 2,
  },
  play: async () => {
    const dialog = await screen.findByRole("dialog", { name: "Keep this in mind" });
    const combobox = within(dialog).getByRole("combobox");

    await waitFor(() => expect(combobox).toBeVisible(), { timeout: 3000 });
  },
};

export const CloseButtonCallsOnOpenChange: Story = {
  play: async ({ args }) => {
    const dialog = await screen.findByRole("dialog", { name: "Click the Save button" });

    await userEvent.click(within(dialog).getByRole("button", { name: "Close" }));

    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
};
