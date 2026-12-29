import { authulaClient } from "@/lib/authula-client";

export type NotFoundRedirectTarget = "/dashboard" | "/auth/sign-in";

export async function resolveNotFoundRedirectTarget(): Promise<NotFoundRedirectTarget> {
  try {
    await authulaClient.core.getMe();
    return "/dashboard";
  } catch {
    return "/auth/sign-in";
  }
}
