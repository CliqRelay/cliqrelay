import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, screen, userEvent } from "storybook/test";

import { GuideLogoEditor } from "./guide-logo-editor";

const meta = {
  title: "Editor/Guides/GuideLogoEditor",
  component: GuideLogoEditor,
  args: {
    open: true,
    onOpenChange: fn(),
    logo: null,
    onSave: fn(),
  },
} satisfies Meta<typeof GuideLogoEditor>;

export default meta;
type Story = StoryObj<typeof meta>;

export const SavesFaviconFromDomain: Story = {
  args: { onSave: fn() },
  play: async ({ args }) => {
    await userEvent.type(await screen.findByLabelText("Domain"), "react.dev");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await expect(args.onSave).toHaveBeenCalledWith({
      url: "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true",
    });
    await expect(args.onOpenChange).toHaveBeenCalledWith(false);
  },
};

export const SavesUrlOverrideDirectly: Story = {
  args: { onSave: fn() },
  play: async ({ args }) => {
    await userEvent.type(
      await screen.findByLabelText("Image URL override"),
      "https://example.com/custom.png",
    );
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await expect(args.onSave).toHaveBeenCalledWith({ url: "https://example.com/custom.png" });
  },
};

export const ShowsValidationErrorForInvalidDomain: Story = {
  play: async () => {
    await userEvent.type(await screen.findByLabelText("Domain"), "not a domain");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await expect(await screen.findByRole("alert")).toHaveTextContent(/valid domain/i);
  },
};

export const SavesIconWithColour: Story = {
  args: { onSave: fn() },
  play: async ({ args }) => {
    await userEvent.click(await screen.findByRole("tab", { name: "Icon" }));
    await userEvent.type(screen.getByLabelText("Search icons"), "rocket");
    await userEvent.click(await screen.findByRole("button", { name: "rocket" }));
    const hexInput = screen.getByLabelText("Background colour hex");
    await userEvent.clear(hexInput);
    await userEvent.type(hexInput, "#abc123");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await expect(args.onSave).toHaveBeenCalledWith({ icon: "rocket", backgroundColor: "#abc123" });
  },
};

export const SavesNumberedIconByCatalogueName: Story = {
  args: { onSave: fn() },
  play: async ({ args }) => {
    await userEvent.click(await screen.findByRole("tab", { name: "Icon" }));
    await userEvent.type(screen.getByLabelText("Search icons"), "heading-1");
    await userEvent.click(await screen.findByRole("button", { name: "heading-1" }));
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await expect(args.onSave).toHaveBeenCalledWith({
      icon: "heading-1",
      backgroundColor: "#4f46e5",
    });
  },
};

export const ShowsValidationErrorForInvalidColour: Story = {
  play: async () => {
    await userEvent.click(await screen.findByRole("tab", { name: "Icon" }));
    const hexInput = await screen.findByLabelText("Background colour hex");
    await userEvent.clear(hexInput);
    await userEvent.type(hexInput, "red");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await expect(await screen.findByRole("alert")).toHaveTextContent(/hex colour/i);
  },
};

export const SelectsLastIconByScrollingPicker: Story = {
  args: { onSave: fn() },
  play: async ({ args }) => {
    await userEvent.click(await screen.findByRole("tab", { name: "Icon" }));
    const scroller = await screen.findByTestId("icon-picker-scroll");
    const renderedButtonCount = await screen
      .findByRole("button", { name: "a-arrow-down" })
      .then(() => scroller.querySelectorAll("button").length);
    await expect(renderedButtonCount).toBeGreaterThan(0);
    await expect(renderedButtonCount).toBeLessThan(100);
    scroller.scrollTop = scroller.scrollHeight;
    await userEvent.click(await screen.findByRole("button", { name: "zoom-out" }));
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await expect(args.onSave).toHaveBeenCalledWith({
      icon: "zoom-out",
      backgroundColor: "#4f46e5",
    });
  },
};

export const ClearsExistingLogo: Story = {
  args: {
    logo: { icon: "Rocket", backgroundColor: "#abc123" },
    onSave: fn(),
  },
  play: async ({ args }) => {
    await userEvent.click(await screen.findByRole("button", { name: "Clear logo" }));
    await expect(args.onSave).toHaveBeenCalledWith(null);
  },
};

export const KeepsDialogOpenWhenSaveFails: Story = {
  args: { onSave: fn(() => Promise.reject(new Error("offline"))) },
  play: async ({ args }) => {
    await userEvent.type(await screen.findByLabelText("Domain"), "react.dev");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));
    await expect(await screen.findByRole("alert")).toHaveTextContent(/Failed to save/);
    await expect(args.onOpenChange).not.toHaveBeenCalledWith(false);
  },
};
