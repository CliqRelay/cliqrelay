import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fireEvent, fn, screen, userEvent, waitFor, within } from "storybook/test";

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
    mode: "blur",
    error: null,
    isApplying: false,
    onModeChange: fn(),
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

function contentTransform(dialog: HTMLElement) {
  return dialog.querySelector<HTMLElement>("[data-slot='mask-content']")?.style.transform ?? "";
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
    boxes: [{ x: 0.2, y: 0.2, width: 0.3, height: 0.2, mode: "blur" }],
  },
  play: async ({ args }) => {
    const dialog = await findDialog();
    await userEvent.click(within(dialog).getByRole("button", { name: "Remove mask" }));
    await expect(args.onRemove).toHaveBeenCalledWith(0);
  },
};

export const ConfirmsBeforeApplying: Story = {
  args: {
    boxes: [{ x: 0.2, y: 0.2, width: 0.3, height: 0.2, mode: "blur" }],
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

export const ChangesMaskType: Story = {
  play: async ({ args }) => {
    const dialog = await findDialog();
    await userEvent.click(within(dialog).getByRole("combobox", { name: "Mask type" }));
    await userEvent.click(await screen.findByRole("option", { name: "Solid black" }));
    await expect(args.onModeChange).toHaveBeenCalledWith("solid");
  },
};

export const ZoomsWithControls: Story = {
  play: async () => {
    const dialog = await findDialog();
    const zoomLabel = within(dialog).getByRole("button", { name: "Reset zoom" });

    await expect(zoomLabel).toHaveTextContent("100%");

    await userEvent.click(within(dialog).getByRole("button", { name: "Zoom in" }));
    await expect(zoomLabel).toHaveTextContent("125%");

    await userEvent.click(within(dialog).getByRole("button", { name: "Zoom out" }));
    await expect(zoomLabel).toHaveTextContent("100%");
  },
};

export const ZoomsWithScroll: Story = {
  play: async () => {
    const dialog = await findDialog();
    const viewport = dialog.querySelector<HTMLElement>("[data-slot='mask-viewport']");
    if (!viewport) throw new Error("Zoom viewport not rendered");

    fireEvent.wheel(viewport, { deltaY: -100 });

    await waitFor(() =>
      expect(within(dialog).getByRole("button", { name: "Reset zoom" })).not.toHaveTextContent(
        "100%",
      ),
    );
  },
};

export const DrawsAccurateBoxWhileZoomed: Story = {
  play: async ({ args }) => {
    const dialog = await findDialog();
    await userEvent.click(within(dialog).getByRole("button", { name: "Zoom in" }));

    const editor = dialog.querySelector<HTMLElement>("[data-slot='mask-editor']");
    if (!editor) throw new Error("Mask editor not rendered");

    const rect = editor.getBoundingClientRect();
    const point = (ratio: number) => ({
      clientX: rect.left + rect.width * ratio,
      clientY: rect.top + rect.height * ratio,
    });

    fireEvent.pointerDown(editor, { pointerId: 1, button: 0, ...point(0.25) });
    fireEvent.pointerMove(editor, { pointerId: 1, ...point(0.75) });
    fireEvent.pointerUp(editor, { pointerId: 1, ...point(0.75) });

    await waitFor(() => expect(args.onAdd).toHaveBeenCalledTimes(1));
    await expect(args.onAdd).toHaveBeenCalledWith({
      x: expect.closeTo(0.25, 2),
      y: expect.closeTo(0.25, 2),
      width: expect.closeTo(0.5, 2),
      height: expect.closeTo(0.5, 2),
      mode: "blur",
    });
  },
};

export const PansWhileSpaceHeld: Story = {
  play: async () => {
    const dialog = await findDialog();
    await userEvent.click(within(dialog).getByRole("button", { name: "Zoom in" }));
    await userEvent.click(within(dialog).getByRole("button", { name: "Zoom in" }));

    const viewport = dialog.querySelector<HTMLElement>("[data-slot='mask-viewport']");
    if (!viewport) throw new Error("Zoom viewport not rendered");

    const before = contentTransform(dialog);

    fireEvent.keyDown(window, { code: "Space" });
    fireEvent.pointerDown(viewport, { pointerId: 1, button: 0, clientX: 200, clientY: 200 });
    fireEvent.pointerMove(viewport, { pointerId: 1, clientX: 260, clientY: 240 });
    fireEvent.pointerUp(viewport, { pointerId: 1, clientX: 260, clientY: 240 });
    fireEvent.keyUp(window, { code: "Space" });

    await waitFor(() => expect(contentTransform(dialog)).not.toBe(before));
  },
};

export const SpaceDisablesDrawing: Story = {
  play: async ({ args }) => {
    const dialog = await findDialog();
    const editor = dialog.querySelector<HTMLElement>("[data-slot='mask-editor']");
    if (!editor) throw new Error("Mask editor not rendered");

    const rect = editor.getBoundingClientRect();

    fireEvent.keyDown(window, { code: "Space" });
    fireEvent.pointerDown(editor, {
      pointerId: 1,
      button: 0,
      clientX: rect.left + 10,
      clientY: rect.top + 10,
    });
    fireEvent.pointerMove(editor, {
      pointerId: 1,
      clientX: rect.left + 60,
      clientY: rect.top + 60,
    });
    fireEvent.pointerUp(editor, {
      pointerId: 1,
      clientX: rect.left + 60,
      clientY: rect.top + 60,
    });
    fireEvent.keyUp(window, { code: "Space" });

    await expect(args.onAdd).not.toHaveBeenCalled();
  },
};
