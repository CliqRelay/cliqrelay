import { useState } from "react";

import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, screen, userEvent, waitFor, within } from "storybook/test";

import { StepsViewToggle } from "./steps-view-toggle";
import type { StepsViewMode } from "@/models";

const meta = {
  title: "Editor/Widgets/StepsViewToggle",
  component: StepsViewToggle,
  args: {
    value: "list",
    onValueChange: fn(),
  },
  render: function Render(args) {
    const [value, setValue] = useState<StepsViewMode>("list");

    return (
      <StepsViewToggle
        {...args}
        value={value}
        onValueChange={(nextValue) => {
          setValue(nextValue);
          args.onValueChange(nextValue);
        }}
      />
    );
  },
} satisfies Meta<typeof StepsViewToggle>;

export default meta;
type Story = StoryObj<typeof meta>;

export const SwitchesBetweenListAndGrid: Story = {
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    const listButton = canvas.getByRole("button", { name: "List view" });
    const gridButton = canvas.getByRole("button", { name: "Grid view" });

    await expect(listButton).toHaveAttribute("aria-pressed", "true");
    await expect(gridButton).toHaveAttribute("aria-pressed", "false");

    await userEvent.click(gridButton);

    await waitFor(() => expect(args.onValueChange).toHaveBeenCalledWith("grid"));
    await expect(gridButton).toHaveAttribute("aria-pressed", "true");
    await expect(listButton).toHaveAttribute("aria-pressed", "false");

    await userEvent.click(listButton);

    await waitFor(() => expect(args.onValueChange).toHaveBeenCalledWith("list"));
    await expect(listButton).toHaveAttribute("aria-pressed", "true");
    await expect(gridButton).toHaveAttribute("aria-pressed", "false");
  },
};

export const HoverShowsLabelTooltip: Story = {
  render: (args) => <StepsViewToggle {...args} orientation="vertical" />,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);

    await userEvent.hover(canvas.getByRole("button", { name: "Grid view" }));

    await expect(await screen.findByRole("tooltip")).toHaveTextContent("Grid view");
  },
};

export const VerticalOrientationStacksButtons: Story = {
  render: (args) => <StepsViewToggle {...args} orientation="vertical" />,
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const listButton = canvas.getByRole("button", { name: "List view" });
    const gridButton = canvas.getByRole("button", { name: "Grid view" });

    await expect(listButton).toHaveAttribute("aria-pressed", "true");
    await expect(listButton.getBoundingClientRect().bottom).toBeLessThanOrEqual(
      gridButton.getBoundingClientRect().top,
    );
  },
};
