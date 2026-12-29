import { afterEach, describe, expect, test, vi } from "vitest";

import { resolveNotFoundRedirectTarget } from "./not-found-redirect";
import { authulaClient } from "@/lib/authula-client";

vi.mock("@/lib/authula-client", () => ({
  authulaClient: {
    core: {
      getMe: vi.fn(),
    },
  },
}));

describe("resolveNotFoundRedirectTarget", () => {
  afterEach(() => {
    vi.clearAllMocks();
  });

  test("should redirect to the dashboard when the user is signed in", async () => {
    // Arrange
    vi.mocked(authulaClient.core.getMe).mockResolvedValue({
      user: { id: "user-1" },
    } as Awaited<ReturnType<typeof authulaClient.core.getMe>>);

    // Act
    const target = await resolveNotFoundRedirectTarget();

    // Assert
    expect(target).toBe("/dashboard");
  });

  test("should redirect to sign in when the user is not signed in", async () => {
    // Arrange
    vi.mocked(authulaClient.core.getMe).mockRejectedValue(new Error("Unauthorized"));

    // Act
    const target = await resolveNotFoundRedirectTarget();

    // Assert
    expect(target).toBe("/auth/sign-in");
  });
});
