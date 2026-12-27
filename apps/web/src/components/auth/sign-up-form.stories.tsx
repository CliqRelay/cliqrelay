import type { Meta, StoryObj } from "@storybook/react-vite";

import { expect, fn, userEvent, within } from "storybook/test";

import { SignUpForm } from "./sign-up-form";
import { MARKETING_CONSENT_NOTICE } from "@/models";

const meta = {
  title: "Auth/SignUpForm",
  component: SignUpForm,
  args: {
    onSubmit: fn(async () => undefined),
    onError: fn(),
  },
} satisfies Meta<typeof SignUpForm>;

export default meta;
type Story = StoryObj<typeof meta>;

async function fillValidForm(canvas: ReturnType<typeof within>) {
  await userEvent.type(canvas.getByLabelText("Full Name"), "John Doe");
  await userEvent.type(canvas.getByLabelText("Email"), "john.doe@example.com");
  await userEvent.type(canvas.getByLabelText("Password", { exact: true }), "Password123!");
  await userEvent.type(canvas.getByLabelText("Confirm Password"), "Password123!");
}

export const MarketingConsentIsUncheckedByDefault: Story = {
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    const consent = canvas.getByRole("checkbox", {
      name: MARKETING_CONSENT_NOTICE,
    });

    await expect(consent).not.toBeChecked();
    await expect(canvas.getByRole("button", { name: "Sign Up" })).toBeDisabled();

    await fillValidForm(canvas);
    await userEvent.click(canvas.getByRole("button", { name: "Sign Up" }));

    await expect(args.onSubmit).toHaveBeenCalledWith(
      expect.objectContaining({ marketingConsent: false }),
    );
  },
};

export const CheckedMarketingConsentIsSubmitted: Story = {
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    const consent = canvas.getByRole("checkbox", {
      name: MARKETING_CONSENT_NOTICE,
    });

    await userEvent.click(consent);
    await expect(consent).toBeChecked();

    await fillValidForm(canvas);
    await userEvent.click(canvas.getByRole("button", { name: "Sign Up" }));

    await expect(args.onSubmit).toHaveBeenCalledWith(
      expect.objectContaining({ marketingConsent: true }),
    );
  },
};

export const ShowsValidationErrors: Story = {
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);

    await userEvent.type(canvas.getByLabelText("Email"), "not-an-email");
    await expect(await canvas.findByText("Please enter a valid email address")).toBeInTheDocument();
    await expect(canvas.getByLabelText("Email")).toHaveAttribute("aria-invalid", "true");

    await userEvent.type(canvas.getByLabelText("Full Name"), "John Doe");
    await userEvent.clear(canvas.getByLabelText("Email"));
    await userEvent.type(canvas.getByLabelText("Email"), "john.doe@example.com");
    await userEvent.type(canvas.getByLabelText("Password", { exact: true }), "Password123!");
    await userEvent.type(canvas.getByLabelText("Confirm Password"), "Password456!");
    await expect(await canvas.findByText("Passwords don't match")).toBeInTheDocument();

    await expect(canvas.getByRole("button", { name: "Sign Up" })).toBeDisabled();
    await expect(args.onSubmit).not.toHaveBeenCalled();
  },
};
