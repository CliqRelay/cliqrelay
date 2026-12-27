import { expect, test } from "@playwright/test";

import { createGuideOwner, createGuideWithSteps, type GuideOwner } from "./support/seed";

const GUIDE_TITLE = "Public test guide";
const GUIDE_STEP_HEADING = "Overview";

let owner: GuideOwner;

test.beforeAll(async () => {
  owner = await createGuideOwner();
});

test.afterAll(async () => {
  await owner.api.dispose();
});

async function createGuide(visibility: "private" | "team" | "public", published: boolean) {
  return createGuideWithSteps(owner, {
    title: GUIDE_TITLE,
    description: "A guide for public access testing",
    metadata: {},
    steps: [
      {
        type: "canvas",
        canvas_content: {
          type: "header",
          heading_text: GUIDE_STEP_HEADING,
          body_text: "An introduction to this guide.",
        },
      },
    ],
    visibility,
    published,
  });
}

test("signed-out visitor can view a public published guide from its dashboard link", async ({
  page,
}) => {
  const guideId = await createGuide("public", true);

  await page.goto(`/dashboard/guides/${guideId}`);

  await expect(page).toHaveURL(`/guides/${guideId}`);
  await expect(page.getByRole("heading", { name: GUIDE_TITLE })).toBeVisible();
  await expect(page.getByText(GUIDE_STEP_HEADING)).toBeVisible();
});

for (const { name, visibility, published } of [
  { name: "a private guide", visibility: "private", published: true },
  { name: "a public draft", visibility: "public", published: false },
] as const) {
  test(`signed-out visitor cannot view ${name}`, async ({ page }) => {
    const guideId = await createGuide(visibility, published);

    await page.goto(`/dashboard/guides/${guideId}`);

    await expect(page).toHaveURL(`/guides/${guideId}`);
    await expect(page.getByRole("heading", { name: "Guide unavailable" })).toBeVisible();
    await expect(page.getByText(GUIDE_TITLE)).toBeHidden();
  });
}
