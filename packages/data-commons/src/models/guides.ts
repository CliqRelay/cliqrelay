import { z } from "zod";

export const GUIDE_LOGO_BACKGROUND_COLOR_PATTERN = /^#[0-9a-fA-F]{6}$/;

const httpUrlSchema = z.string().refine((value) => {
  if (value !== value.trim() || !/^https?:\/\/[^/\s\\]/i.test(value)) {
    return false;
  }
  try {
    const url = new URL(value);
    if (!url.hostname) {
      return false;
    }
    if (url.port) {
      const port = Number(url.port);
      return Number.isInteger(port) && port >= 1 && port <= 65535;
    }
    return url.protocol === "http:" || url.protocol === "https:";
  } catch {
    return false;
  }
}, "Must be an absolute http or https URL");

export const guideLogoSchema = z.union([
  z.strictObject({ url: httpUrlSchema }),
  z.strictObject({
    icon: z.string().trim().min(1),
    backgroundColor: z.string().regex(GUIDE_LOGO_BACKGROUND_COLOR_PATTERN),
  }),
]);
export type GuideLogo = z.infer<typeof guideLogoSchema>;

const HOSTNAME_PATTERN = /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]*[a-z0-9])?)*$/i;

const stripWww = (hostname: string): string =>
  hostname.toLowerCase().startsWith("www.") ? hostname.slice(4) : hostname;

const toHostname = (value: string): string | null => {
  const trimmed = value.trim();
  if (!trimmed) {
    return null;
  }

  const schemeMatch = trimmed.match(/^([a-z][a-z0-9+.-]*):\/\//i);
  if (schemeMatch && !["http", "https"].includes((schemeMatch[1] ?? "").toLowerCase())) {
    return null;
  }

  try {
    const url = new URL(schemeMatch ? trimmed : `https://${trimmed}`);
    const hostname = stripWww(url.hostname);
    return HOSTNAME_PATTERN.test(hostname) ? hostname : null;
  } catch {
    return null;
  }
};

export const buildFaviconUrl = (domain: string, faviconServiceUrl: string): string | null => {
  const hostname = toHostname(domain);
  return hostname ? faviconServiceUrl.replaceAll("{hostname}", hostname) : null;
};

export const GUIDE_DOMAIN_LIST_MAX_LENGTH = 100;

export const normalizeGuideDomain = (value: string): string | null => {
  const hostname = toHostname(value);
  if (!hostname || !hostname.includes(".")) {
    return null;
  }
  const tld = hostname.split(".").at(-1) ?? "";
  if (tld.length < 2 || /^[0-9]+$/.test(tld)) {
    return null;
  }
  return hostname;
};

export const guideDomainListSchema = z
  .array(
    z
      .string()
      .refine((value) => normalizeGuideDomain(value) === value, "Must be a normalised hostname"),
  )
  .max(GUIDE_DOMAIN_LIST_MAX_LENGTH)
  .refine((value) => new Set(value).size === value.length, "Must not contain duplicates");
export type GuideDomainList = z.infer<typeof guideDomainListSchema>;

const MULTI_PART_SUFFIX_SECOND_LEVELS = new Set(["co", "com", "org", "ac", "gov", "net"]);

export const getGuideDomainLabel = (hostname: string): string => {
  const labels = (
    normalizeGuideDomain(hostname) ?? hostname.toLowerCase().replace(/^www\./, "")
  ).split(".");
  const tld = labels.at(-1) ?? "";
  const secondLast = labels.at(-2) ?? "";
  const registrableLabel =
    labels.length >= 3 && tld.length === 2 && MULTI_PART_SUFFIX_SECOND_LEVELS.has(secondLast)
      ? (labels.at(-3) ?? secondLast)
      : secondLast || (labels.at(-1) ?? hostname);
  return registrableLabel.charAt(0).toUpperCase() + registrableLabel.slice(1).toLowerCase();
};

export const buildProbeFaviconUrl = (domain: string, faviconServiceUrl: string): string | null => {
  const faviconUrl = buildFaviconUrl(domain, faviconServiceUrl);
  if (!faviconUrl) {
    return null;
  }
  try {
    const url = new URL(faviconUrl);
    url.searchParams.set("throw-error-on-404", "true");
    return url.toString();
  } catch {
    const separator = faviconUrl.includes("?") ? "&" : "?";
    return `${faviconUrl.replace(/([?&])throw-error-on-404=[^&]*/, "$1throw-error-on-404=true")}${faviconUrl.includes("throw-error-on-404=") ? "" : `${separator}throw-error-on-404=true`}`;
  }
};

const GUIDE_DOMAIN_LIST_MAX = GUIDE_DOMAIN_LIST_MAX_LENGTH;

const readGuideDomainList = (value: unknown): string[] => {
  if (!Array.isArray(value)) {
    return [];
  }
  const seen = new Set<string>();
  const domains: string[] = [];
  for (const entry of value) {
    if (typeof entry !== "string") {
      continue;
    }
    const hostname = normalizeGuideDomain(entry);
    if (!hostname || seen.has(hostname)) {
      continue;
    }
    seen.add(hostname);
    domains.push(hostname);
    if (domains.length >= GUIDE_DOMAIN_LIST_MAX) {
      break;
    }
  }
  return domains;
};

export const getGuideDomains = (metadata: Record<string, unknown> | null | undefined): string[] =>
  readGuideDomainList(metadata?.domains);

export const getGuideExcludedDomains = (
  metadata: Record<string, unknown> | null | undefined,
): string[] => readGuideDomainList(metadata?.excludedDomains ?? metadata?.excluded_domains);

const writeGuideDomainList = (
  metadata: Record<string, unknown> | null | undefined,
  key: "domains" | "excludedDomains",
  snakeKey: "excluded_domains" | null,
  domains: string[],
): Record<string, unknown> => {
  const next: Record<string, unknown> = { ...metadata };
  if (snakeKey) {
    delete next[snakeKey];
  }
  next[key] = readGuideDomainList(domains);
  return next;
};

export const setGuideDomains = (
  metadata: Record<string, unknown> | null | undefined,
  domains: string[],
): Record<string, unknown> => writeGuideDomainList(metadata, "domains", null, domains);

export const setGuideExcludedDomains = (
  metadata: Record<string, unknown> | null | undefined,
  excludedDomains: string[],
): Record<string, unknown> =>
  writeGuideDomainList(metadata, "excludedDomains", "excluded_domains", excludedDomains);

export const getDisplayedGuideDomains = (
  metadata: Record<string, unknown> | null | undefined,
  stepDomains: string[],
): string[] => {
  const excluded = new Set(getGuideExcludedDomains(metadata));
  const seen = new Set<string>();
  const displayed: string[] = [];
  for (const domain of [...stepDomains, ...getGuideDomains(metadata)]) {
    const hostname = normalizeGuideDomain(domain);
    if (!hostname || excluded.has(hostname) || seen.has(hostname)) {
      continue;
    }
    seen.add(hostname);
    displayed.push(hostname);
  }
  return displayed;
};

export const buildFaviconLogoFromUrl = (
  value: string,
  faviconServiceUrl: string,
): GuideLogo | null => {
  try {
    const url = new URL(value);
    if (url.protocol !== "http:" && url.protocol !== "https:") {
      return null;
    }
  } catch {
    return null;
  }

  const faviconUrl = buildFaviconUrl(value, faviconServiceUrl);
  return faviconUrl ? { url: faviconUrl } : null;
};

export const getGuideLogo = (
  metadata: Record<string, unknown> | null | undefined,
): GuideLogo | null => {
  if (!metadata || typeof metadata !== "object") {
    return null;
  }

  const result = guideLogoSchema.safeParse(metadata.logo);
  return result.success ? result.data : null;
};

export const setGuideLogo = (
  metadata: Record<string, unknown> | null | undefined,
  logo: GuideLogo | null,
): Record<string, unknown> => {
  const next: Record<string, unknown> = { ...metadata };
  if (logo === null) {
    delete next.logo;
  } else {
    next.logo = logo;
  }
  return next;
};
