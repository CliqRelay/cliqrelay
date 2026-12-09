import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fireEvent, fn, userEvent, waitFor, within } from "storybook/test";

import { MaskEditor } from "./mask-editor";

const meta = {
  title: "Editor/Steps/MaskEditor",
  component: MaskEditor,
  args: {
    boxes: [],
    error: null,
    isApplying: false,
    onAdd: fn(),
    onRemove: fn(),
    onApply: fn(),
    onCancel: fn(),
  },
  decorators: [
    (Story) => (
      <div className="relative h-[360px] w-[640px] overflow-hidden rounded-md border bg-muted">
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof MaskEditor>;

export default meta;
type Story = StoryObj<typeof meta>;

export const DrawsBox: Story = {
  play: async ({ canvasElement, args }) => {
    const editor = canvasElement.querySelector<HTMLElement>("[data-slot='mask-editor']");
    if (!editor) throw new Error("Mask editor not rendered");

    const rect = editor.getBoundingClientRect();
    const startX = rect.left + 20;
    const startY = rect.top + 20;
    const endX = rect.left + 220;
    const endY = rect.top + 120;

    fireEvent.pointerDown(editor, { pointerId: 1, button: 0, clientX: startX, clientY: startY });
    fireEvent.pointerMove(editor, { pointerId: 1, clientX: endX, clientY: endY });
    fireEvent.pointerUp(editor, { pointerId: 1, clientX: endX, clientY: endY });

    await waitFor(() => expect(args.onAdd).toHaveBeenCalledTimes(1));
  },
};

export const RemovesBox: Story = {
  args: {
    boxes: [{ x: 0.2, y: 0.2, width: 0.3, height: 0.2 }],
  },
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole("button", { name: "Remove mask" }));
    await expect(args.onRemove).toHaveBeenCalledWith(0);
  },
};

export const ShowsError: Story = {
  args: {
    error: "Redaction boxes must not overlap",
  },
  play: async ({ canvasElement }) => {
    await expect(
      within(canvasElement).getByText("Redaction boxes must not overlap"),
    ).toBeInTheDocument();
  },
};

export const ConfirmsBeforeApplying: Story = {
  args: {
    boxes: [{ x: 0.2, y: 0.2, width: 0.3, height: 0.2 }],
  },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);

    await userEvent.click(canvas.getByRole("button", { name: "Apply" }));
    await expect(canvas.getByText("This cannot be undone.")).toBeInTheDocument();
    await expect(args.onApply).not.toHaveBeenCalled();

    await userEvent.click(canvas.getByRole("button", { name: "Confirm" }));
    await expect(args.onApply).toHaveBeenCalledTimes(1);
  },
};
