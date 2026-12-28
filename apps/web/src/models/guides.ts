import { iconNames } from "lucide-react/dynamic";

import type { Guide } from "@repo/api-client";
import {
  getGuideDomains,
  getGuideExcludedDomains,
  getGuideLogo,
  normalizeGuideDomain,
  setGuideDomains,
  setGuideExcludedDomains,
  setGuideLogo,
} from "@repo/data-commons";

export type GuideAction = "publish" | "archive" | "unarchive" | "restore" | "duplicate" | "delete";

const DASHBOARD_GUIDE_PATH = /^\/dashboard\/guides\/([^/]+)\/?$/;

export function getGuideIdFromDashboardPath(pathname: string): string | null {
  return DASHBOARD_GUIDE_PATH.exec(pathname)?.[1] ?? null;
}

export function getPublicGuideUrl(origin: string, guideId: string): string {
  return `${origin}/guides/${guideId}`;
}

export const PUBLIC_DRAFT_HINT = "Only visible to others once published";

export function kebabToLucideIconName(name: string): string {
  return name
    .split("-")
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join("");
}

const knownIconNames = new Set<string>(iconNames);
const kebabByPascalCaseName = new Map<string, string>(
  iconNames.map((name) => [kebabToLucideIconName(name), name]),
);

export function lucideIconNameToKebab(name: string): string {
  if (knownIconNames.has(name)) {
    return name;
  }
  return (
    kebabByPascalCaseName.get(name) ??
    name
      .replace(/([a-z0-9])([A-Z])/g, "$1-$2")
      .replace(/([A-Z]+)([A-Z][a-z])/g, "$1-$2")
      .toLowerCase()
  );
}

export function getGuideLogoContrastColor(backgroundColor: string): string {
  const match = /^#?([0-9a-fA-F]{6})$/.exec(backgroundColor.trim());
  if (!match) {
    return "#ffffff";
  }
  const hex = match[1];
  const r = parseInt(hex.slice(0, 2), 16);
  const g = parseInt(hex.slice(2, 4), 16);
  const b = parseInt(hex.slice(4, 6), 16);
  const luminance = (0.299 * r + 0.587 * g + 0.114 * b) / 255;
  return luminance > 0.6 ? "#111827" : "#ffffff";
}

export function getStepGuideDomains(steps: Array<{ url?: string | null }>): string[] {
  const domains = new Set<string>();
  for (const step of steps) {
    if (!step.url) {
      continue;
    }
    const hostname = normalizeGuideDomain(step.url);
    if (hostname) {
      domains.add(hostname);
    }
  }
  return [...domains];
}

export function mergeGuideMetadataUpdates(
  freshMetadata: Record<string, unknown> | null | undefined,
  updatesMetadata: Record<string, unknown> | null | undefined,
): Record<string, unknown> | null {
  if (!updatesMetadata) {
    return setGuideLogo(freshMetadata, null);
  }

  let nextMetadata = freshMetadata as Record<string, unknown> | null | undefined;
  if ("logo" in updatesMetadata) {
    nextMetadata = setGuideLogo(
      nextMetadata,
      updatesMetadata.logo === null ? null : getGuideLogo(updatesMetadata),
    );
  }
  if ("domains" in updatesMetadata) {
    nextMetadata = setGuideDomains(nextMetadata, getGuideDomains(updatesMetadata));
  }
  if ("excludedDomains" in updatesMetadata || "excluded_domains" in updatesMetadata) {
    nextMetadata = setGuideExcludedDomains(nextMetadata, getGuideExcludedDomains(updatesMetadata));
  }
  return nextMetadata ?? null;
}

export function getGuideLinkAudience(guide: Pick<Guide, "visibility" | "status">): string {
  switch (guide.visibility) {
    case "public":
      return guide.status === "published"
        ? "Anyone with the link can view this guide"
        : PUBLIC_DRAFT_HINT;
    case "team":
      return "Only your team can view this guide";
    case "private":
      return "Only you can view this guide";
  }
}
