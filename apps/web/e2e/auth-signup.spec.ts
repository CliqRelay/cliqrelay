import { expect, test, type Page } from "@playwright/test";

import { MARKETING_CONSENT_METADATA_KEY, MARKETING_CONSENT_NOTICE } from "../src/models/auth";

const SIGN_UP_PATH = "**/api/v1/auth/email-password/sign-up";

async function stubSignupRequests(page: Page, signUpBodies: string[]) {
  await page.route("**/api/v1/auth/me", (route) =>
    route.fulfill({
      status: 401,
      contentType: "application/json",
      body: JSON.stringify({ message: "Unauthorized" }),
    }),
  );
  await page.route(SIGN_UP_PATH, async (route) => {
    signUpBodies.push(route.request().postData() ?? "");
    await route.fulfill({
      status: 201,
      contentType: "application/json",
      body: JSON.stringify({
        user: { id: "user-e2e", name: "John Doe", email: "john.doe@example.com" },
        session: null,
      }),
    });
  });
}

for (const consent of [false, true]) {
  test(`signup submits marketingConsent=${consent} in metadata`, async ({ page }) => {
    const signUpBodies: string[] = [];
    await stubSignupRequests(page, signUpBodies);

    await page.goto("/auth/sign-up");
    await expect
      .poll(
        () =>
          page.evaluate(() => {
            const checkbox = document.querySelector("#marketingConsent");
            return Object.keys(checkbox ?? {}).some((key) => key.startsWith("__reactProps"));
          }),
        { timeout: 60_000 },
      )
      .toBe(true);

    const checkbox = page.getByRole("checkbox", {
      name: MARKETING_CONSENT_NOTICE,
    });
    await expect(checkbox).not.toBeChecked();
    if (consent) {
      await checkbox.click();
      await expect(checkbox).toBeChecked();
    }

    await page.getByLabel("Full Name").fill("John Doe");
    await page.getByLabel("Email").fill("john.doe@example.com");
    await page.getByLabel("Password", { exact: true }).fill("Password123!");
    await page.getByLabel("Confirm Password", { exact: true }).fill("Password123!");
    await page.getByRole("button", { name: "Sign Up" }).click();

    await expect.poll(() => signUpBodies.length).toBe(1);
    const body = JSON.parse(signUpBodies[0]);
    expect(body.metadata[MARKETING_CONSENT_METADATA_KEY]).toBe(consent);
  });
}
