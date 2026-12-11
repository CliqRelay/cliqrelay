import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, screen, userEvent, waitFor, within } from "storybook/test";

import { StepMaskDialog } from "./step-mask-dialog";
import { TEST_IMAGE_URL } from "@/test/fixtures/steps";

const meta = {
  title: "Editor/Steps/StepMaskDialog",
  component: StepMaskDialog,
  args: {
    open: true,
    onOpenChange: fn(),
    src: TEST_IMAGE_URL,
    alt: "Step screenshot",
    boxes: [],
    error: null,
    isApplying: false,
    onAdd: fn(),
    onRemove: fn(),
    onApply: fn(),
  },
} satisfies Meta<typeof StepMaskDialog>;

export default meta;
type Story = StoryObj<typeof meta>;

async function findDialog() {
  return screen.findByRole("dialog", { name: "Mask screenshot" });
}

export const RendersScreenshotAndDrawingSurface: Story = {
  play: async () => {
    const dialog = await findDialog();
    await expect(within(dialog).getByRole("img", { name: "Step screenshot" })).toBeInTheDocument();
    await expect(dialog.querySelector("[data-slot='mask-editor']")).toBeInTheDocument();
  },
};

export const ShowsError: Story = {
  args: {
    error: "Redaction boxes must not overlap",
  },
  play: async () => {
    await expect(await screen.findByText("Redaction boxes must not overlap")).toBeInTheDocument();
  },
};

export const RemovesBox: Story = {
  args: {
    boxes: [{ x: 0.2, y: 0.2, width: 0.3, height: 0.2 }],
  },
  play: async ({ args }) => {
    const dialog = await findDialog();
    await userEvent.click(within(dialog).getByRole("button", { name: "Remove mask" }));
    await expect(args.onRemove).toHaveBeenCalledWith(0);
  },
};

export const ConfirmsBeforeApplying: Story = {
  args: {
    boxes: [{ x: 0.2, y: 0.2, width: 0.3, height: 0.2 }],
  },
  play: async ({ args }) => {
    const dialog = await findDialog();

    await userEvent.click(within(dialog).getByRole("button", { name: "Apply" }));
    await expect(within(dialog).getByText("This cannot be undone.")).toBeInTheDocument();
    await expect(args.onApply).not.toHaveBeenCalled();

    await userEvent.click(within(dialog).getByRole("button", { name: "Confirm" }));
    await waitFor(() => expect(args.onApply).toHaveBeenCalledTimes(1));
  },
};

export const ClosesDialog: Story = {
  play: async ({ args }) => {
    const dialog = await findDialog();
    await userEvent.click(within(dialog).getByRole("button", { name: "Close mask dialog" }));
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
};
