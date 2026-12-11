import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fireEvent, fn, userEvent, waitFor, within } from "storybook/test";

import { MaskEditor } from "./mask-editor";

const meta = {
  title: "Editor/Steps/MaskEditor",
  component: MaskEditor,
  args: {
    boxes: [],
    onAdd: fn(),
    onRemove: fn(),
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

export const KeepsRemoveControlReadableWhenZoomed: Story = {
  args: {
    boxes: [{ x: 0.2, y: 0.2, width: 0.3, height: 0.2 }],
    zoom: 2,
  },
  play: async ({ canvasElement }) => {
    const remove = within(canvasElement).getByRole("button", { name: "Remove mask" });
    await expect(remove.style.transform).toBe("scale(0.5)");
  },
};

export const DisabledDoesNotDraw: Story = {
  args: {
    enabled: false,
  },
  play: async ({ canvasElement, args }) => {
    const editor = canvasElement.querySelector<HTMLElement>("[data-slot='mask-editor']");
    if (!editor) throw new Error("Mask editor not rendered");

    const rect = editor.getBoundingClientRect();

    fireEvent.pointerDown(editor, {
      pointerId: 1,
      button: 0,
      clientX: rect.left + 20,
      clientY: rect.top + 20,
    });
    fireEvent.pointerMove(editor, {
      pointerId: 1,
      clientX: rect.left + 120,
      clientY: rect.top + 80,
    });
    fireEvent.pointerUp(editor, {
      pointerId: 1,
      clientX: rect.left + 120,
      clientY: rect.top + 80,
    });

    await expect(args.onAdd).not.toHaveBeenCalled();
  },
};
