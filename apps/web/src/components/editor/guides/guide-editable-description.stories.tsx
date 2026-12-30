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

export const DoesNotSaveOnBlurWhenUnchanged: Story = {
  render: (args) => <BlurSaveHarness onUpdate={args.onUpdate} />,
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByText("Existing description"));

    await userEvent.tab();

    await expect(args.onUpdate).not.toHaveBeenCalled();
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
