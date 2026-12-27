import type { User as AuthulaUser } from "authula/models";

export type AppUser = Omit<AuthulaUser, "metadata"> & {
  metadata: Record<string, any>;
};

export const MARKETING_CONSENT_METADATA_KEY = "marketing_consent";
export const MARKETING_CONSENT_NOTICE =
  "Send me occasional product updates, new features and news.";
