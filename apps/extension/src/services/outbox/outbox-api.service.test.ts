import { beforeEach, describe, expect, test, vi } from "vitest";

import { api, type CreateStepResponse, type StepAction } from "@repo/api-client";

import { createOutboxApi, OutboxPermanentError } from "./outbox-api.service";
import type { OutboxCreateStepInput } from "@/models";

vi.mock("@repo/api-client", () => ({
  StepAction: {
    click: "click",
    input: "input",
    navigation: "navigation",
    keypress: "keypress",
  },
  api: {
    guides: {
      createGuide: vi.fn(),
      getGuideById: vi.fn(),
      updateGuide: vi.fn(),
    },
    steps: {
      createStep: vi.fn(),
    },
  },
}));

vi.mock("@/lib/csrf", () => ({
  withCsrf: vi.fn(async () => ({})),
}));

const serverStepId = "server-step-1";

const createStepResponse = { step: { id: serverStepId } } as unknown as CreateStepResponse;

const stepInput: OutboxCreateStepInput = {
  guideId: "guide-1",
  clientStepId: "client-step-1",
  action: "click",
  actionText: "Click the button",
  url: "https://example.com",
  targetElement: { selector: "#button" },
  insertAfterStepId: "server-step-0",
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe("outbox api", () => {
  describe("createGuide", () => {
    test("sends the logo as guide metadata", async () => {
      vi.mocked(api.guides.createGuide).mockResolvedValue({
        guide: { id: "guide-1" },
      } as never);
      const logo = {
        url: "https://favicon.example.com/react.dev?larger=true&throw-error-on-404=true",
      };

      await expect(
        createOutboxApi().createGuide({
          title: "Guide",
          teamId: "team-1",
          clientGuideId: "client-1",
          logo,
        }),
      ).resolves.toEqual({ id: "guide-1" });

      expect(api.guides.createGuide).toHaveBeenCalledWith(
        {
          title: "Guide",
          teamId: "team-1",
          clientGuideId: "client-1",
          metadata: { logo },
        },
        {},
      );
    });

    test("omits metadata when there is no logo", async () => {
      vi.mocked(api.guides.createGuide).mockResolvedValue({
        guide: { id: "guide-1" },
      } as never);

      await createOutboxApi().createGuide({
        title: "Guide",
        teamId: "team-1",
        clientGuideId: "client-1",
      });

      expect(api.guides.createGuide).toHaveBeenCalledWith(
        { title: "Guide", teamId: "team-1", clientGuideId: "client-1" },
        {},
      );
    });
  });

  describe("getGuideMetadata", () => {
    test("returns the guide metadata", async () => {
      vi.mocked(api.guides.getGuideById).mockResolvedValue({
        guide: { id: "guide-1", metadata: { domains: ["react.dev"] } },
      } as never);

      await expect(createOutboxApi().getGuideMetadata("guide-1")).resolves.toEqual({
        domains: ["react.dev"],
      });
      expect(api.guides.getGuideById).toHaveBeenCalledWith("guide-1", {});
    });

    test("returns null when the guide has no metadata", async () => {
      vi.mocked(api.guides.getGuideById).mockResolvedValue({
        guide: { id: "guide-1", metadata: null },
      } as never);

      await expect(createOutboxApi().getGuideMetadata("guide-1")).resolves.toBeNull();
    });
  });

  describe("updateGuideMetadata", () => {
    test("patches the guide with the given metadata", async () => {
      vi.mocked(api.guides.updateGuide).mockResolvedValue({ guide: { id: "guide-1" } } as never);

      await createOutboxApi().updateGuideMetadata("guide-1", {
        logo: { url: "https://favicon.example.com/react.dev" },
      });

      expect(api.guides.updateGuide).toHaveBeenCalledWith(
        "guide-1",
        { metadata: { logo: { url: "https://favicon.example.com/react.dev" } } },
        {},
      );
    });
  });

  describe("createStep", () => {
    test("sends a valid stored action to the API", async () => {
      vi.mocked(api.steps.createStep).mockResolvedValue(createStepResponse);

      await expect(createOutboxApi().createStep(stepInput)).resolves.toEqual({
        id: serverStepId,
      });

      expect(api.steps.createStep).toHaveBeenCalledWith(
        {
          guideId: "guide-1",
          clientStepId: "client-step-1",
          type: "interaction",
          action: "click",
          url: "https://example.com",
          actionText: "Click the button",
          targetElement: { selector: "#button" },
          insertAfterStepId: "server-step-0",
        },
        {},
      );
    });

    test("rejects an invalid stored action without calling the API", async () => {
      const invalidInput = {
        ...stepInput,
        action: "explode" as unknown as StepAction,
      };

      const promise = createOutboxApi().createStep(invalidInput);

      await expect(promise).rejects.toBeInstanceOf(OutboxPermanentError);
      await expect(promise).rejects.toMatchObject({ kind: "step-conflict" });

      expect(api.steps.createStep).not.toHaveBeenCalled();
    });
  });
});
