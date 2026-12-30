import { useState } from "react";

import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, userEvent, within } from "storybook/test";

import { GuideEditableDescription } from "./guide-editable-description";

const meta = {
  title: "Editor/Guides/GuideEditableDescription",
  component: GuideEditableDescription,
  args: {
    description: "Existing description",
    isEditMode: true,
    onUpdate: fn(),
    isEditing: false,
    onStartEditing: fn(),
    onStopEditing: fn(),
  },
} satisfies Meta<typeof GuideEditableDescription>;

export default meta;
type Story = StoryObj<typeof meta>;

function BlurSaveHarness({ onUpdate }: { onUpdate?: (description: string | null) => void }) {
  const [description, setDescription] = useState<string | null>("Existing description");
  const [isEditing, setIsEditing] = useState(false);
  return (
    <GuideEditableDescription
      description={description}
      isEditMode
      onUpdate={(value) => {
        setDescription(value);
        onUpdate?.(value);
      }}
      isEditing={isEditing}
      onStartEditing={() => setIsEditing(true)}
      onStopEditing={() => setIsEditing(false)}
    />
  );
}

function FailingBlurSaveHarness() {
  const [description, setDescription] = useState<string | null>("Existing description");
  const [isEditing, setIsEditing] = useState(false);
  return (
    <GuideEditableDescription
      description={description}
      isEditMode
      onUpdate={(value) => {
        setDescription(value);
        return new Promise<boolean>((_resolve, reject) =>
          setTimeout(() => reject(new Error("Failed to save")), 500),
        );
      }}
      isEditing={isEditing}
      onStartEditing={() => setIsEditing(true)}
      onStopEditing={() => setIsEditing(false)}
    />
  );
}

function UnmountSaveHarness({ onUpdate }: { onUpdate?: (description: string | null) => void }) {
  const [description, setDescription] = useState<string | null>("Existing description");
  const [isEditing, setIsEditing] = useState(false);
  const [showEditor, setShowEditor] = useState(true);
  return (
    <>
      {showEditor && (
        <GuideEditableDescription
          description={description}
          isEditMode
          onUpdate={(value) => {
            setDescription(value);
            onUpdate?.(value);
          }}
          isEditing={isEditing}
          onStartEditing={() => setIsEditing(true)}
          onStopEditing={() => setIsEditing(false)}
        />
      )}
      {/* mousedown is prevented so the textarea never blurs, mirroring navigation away mid-edit */}
      <button
        type="button"
        onMouseDown={(e) => {
          e.preventDefault();
          setShowEditor(false);
        }}
      >
        Unmount editor
      </button>
    </>
  );
}

export const ViewMode: Story = {
  args: { isEditMode: false },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByText("Existing description")).toBeInTheDocument();
  },
};

export const SavesOnBlurNotWhileTyping: Story = {
  render: (args) => <BlurSaveHarness onUpdate={args.onUpdate} />,
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByText("Existing description"));
    const input = canvas.getByRole("textbox");

    await userEvent.clear(input);
    await userEvent.type(input, "New description");
    await new Promise((resolve) => setTimeout(resolve, 600));

    await expect(args.onUpdate).not.toHaveBeenCalled();

    await userEvent.tab();

    await expect(args.onUpdate).toHaveBeenCalledTimes(1);
    await expect(args.onUpdate).toHaveBeenCalledWith("New description");
    await expect(canvas.getByText("New description")).toBeInTheDocument();
  },
};

export const RollsBackOnBlurWhenSaveFails: Story = {
  render: () => <FailingBlurSaveHarness />,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByText("Existing description"));
    const input = canvas.getByRole("textbox");

    await userEvent.clear(input);
    await userEvent.type(input, "Unsaved description");
    await userEvent.tab();

    await expect(canvas.getByText("Unsaved description")).toBeInTheDocument();

    await new Promise((resolve) => setTimeout(resolve, 600));

    await expect(canvas.getByText("Existing description")).toBeInTheDocument();
  },
};

export const DoesNotSaveOnBlurWhenUnchanged: Story = {
  render: (args) => <BlurSaveHarness onUpdate={args.onUpdate} />,
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByText("Existing description"));

    await userEvent.tab();

    await expect(args.onUpdate).not.toHaveBeenCalled();
  },
};

export const EscapeCancelsWithoutSaving: Story = {
  render: (args) => <BlurSaveHarness onUpdate={args.onUpdate} />,
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByText("Existing description"));
    const input = canvas.getByRole("textbox");

    await userEvent.clear(input);
    await userEvent.type(input, "Discard me");
    await userEvent.keyboard("{Escape}");

    await expect(args.onUpdate).not.toHaveBeenCalled();
    await expect(canvas.getByText("Existing description")).toBeInTheDocument();
  },
};

export const TrimsWhitespaceOnBlur: Story = {
  render: (args) => <BlurSaveHarness onUpdate={args.onUpdate} />,
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByText("Existing description"));
    const input = canvas.getByRole("textbox");

    await userEvent.clear(input);
    await userEvent.type(input, "  Padded description  ");
    await userEvent.tab();

    await expect(args.onUpdate).toHaveBeenCalledTimes(1);
    await expect(args.onUpdate).toHaveBeenCalledWith("Padded description");
    await expect(canvas.getByText("Padded description")).toBeInTheDocument();
  },
};

export const SavesOnUnmountWithoutBlur: Story = {
  render: (args) => <UnmountSaveHarness onUpdate={args.onUpdate} />,
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByText("Existing description"));
    const input = canvas.getByRole("textbox");

    await userEvent.clear(input);
    await userEvent.type(input, "Saved on unmount");

    await userEvent.click(canvas.getByRole("button", { name: "Unmount editor" }));

    await expect(args.onUpdate).toHaveBeenCalledTimes(1);
    await expect(args.onUpdate).toHaveBeenCalledWith("Saved on unmount");
  },
};

export const SavesNullWhenClearedOnBlur: Story = {
  render: (args) => <BlurSaveHarness onUpdate={args.onUpdate} />,
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByText("Existing description"));
    const input = canvas.getByRole("textbox");

    await userEvent.clear(input);
    await userEvent.tab();

    await expect(args.onUpdate).toHaveBeenCalledTimes(1);
    await expect(args.onUpdate).toHaveBeenCalledWith(null);
    await expect(canvas.getByText("Add a description...")).toBeInTheDocument();
  },
};
