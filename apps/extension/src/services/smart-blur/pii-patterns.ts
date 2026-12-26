import type { PiiMatch, SmartBlurPresetKey } from "@/models";

type PatternDefinition = {
  presetKey: SmartBlurPresetKey;
  regex: RegExp;
  validate?: (text: string) => boolean;
  getValidMatchText?: (text: string) => string | null;
};

const EMAIL_REGEX = /\b[A-Za-z0-9._%+-]{1,64}@[A-Za-z0-9.-]{1,255}\b/g;

const PHONE_CANDIDATE_REGEX =
  /(?<![\d.,])(?:\+\d{1,3}(?:[\s.-]+\(?\d{2,4}\)?){0,3}(?:[\s.-]+\(?\d{2,6}\)?)|0\d{4}[\s.-]\d{2,6}|\(\d{2,4}\)(?:[\s.-]*\d{2,4}){1,3}|\d{2,4}(?:[\s.-]\d{2,4}){1,3}|\+?\d{7,15})(?!\d)(?![.,]\d)/g;

const isValidEmailCandidate = (text: string): boolean => {
  if (text.length > 254) {
    return false;
  }
  const atIndex = text.indexOf("@");
  const local = text.slice(0, atIndex);
  const domain = text.slice(atIndex + 1);
  if (local.startsWith(".") || local.endsWith(".") || local.includes("..")) {
    return false;
  }
  const lastDotIndex = domain.lastIndexOf(".");
  if (lastDotIndex <= 0) {
    return false;
  }
  const tld = domain.slice(lastDotIndex + 1);
  return /^[A-Za-z]{2,}$/.test(tld);
};

const isValidPhoneCandidate = (text: string): boolean => {
  const digits = text.replace(/\D/g, "");
  if (digits.length < 7 || digits.length > 15) {
    return false;
  }
  if (/^\d{4}-\d{2}-\d{2}(?:[T ]|$)/.test(text)) {
    return false;
  }
  if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(text)) {
    return false;
  }
  const hasPlusPrefix = text.startsWith("+");
  const hasParentheses = text.includes("(");
  const hasSeparator = /[\s.-]/.test(text);
  if (!hasPlusPrefix && !hasParentheses && !hasSeparator) {
    return false;
  }
  return true;
};

// A candidate can absorb a following separated number, so retry without its last group.
const getValidPhoneMatchText = (text: string): string | null => {
  let candidate = text;
  while (candidate) {
    if (isValidPhoneCandidate(candidate)) {
      return candidate;
    }
    const shortened = candidate.replace(/[\s.-]+\(?\d+\)?$/, "");
    if (shortened === candidate) {
      return null;
    }
    candidate = shortened;
  }
  return null;
};

const API_KEY_REGEXES: RegExp[] = [
  /\b(?:AKIA|ASIA)[0-9A-Z]{16}\b/g,
  /\b(?:gh[pousr]_[A-Za-z0-9]{36,255}|github_pat_[A-Za-z0-9_]{20,255})\b/g,
  /\bxox[baprs]-[0-9A-Za-z-]{10,}\b/g,
  /\b(?:sk|rk)_(?:live|test)_[A-Za-z0-9]{16,}\b/g,
  /\bAIza[0-9A-Za-z_-]{35}\b/g,
  /\bsk-(?:proj-)?[A-Za-z0-9_-]{20,}\b/g,
  /\beyJ[A-Za-z0-9_-]{5,}\.eyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{8,}\b/g,
];

const createPatternDefinitions = (): PatternDefinition[] => [
  {
    presetKey: "emailAddresses",
    regex: new RegExp(EMAIL_REGEX.source, "g"),
    validate: isValidEmailCandidate,
  },
  {
    presetKey: "phoneNumbers",
    regex: new RegExp(PHONE_CANDIDATE_REGEX.source, "g"),
    getValidMatchText: getValidPhoneMatchText,
  },
  ...API_KEY_REGEXES.map((regex) => ({
    presetKey: "apiKeys" as const,
    regex: new RegExp(regex.source, "g"),
  })),
];

export const findPiiMatches = (
  text: string,
  enabledPresets: Iterable<SmartBlurPresetKey>,
): PiiMatch[] => {
  if (!text) {
    return [];
  }
  const enabled = new Set(enabledPresets);
  if (enabled.size === 0) {
    return [];
  }

  const matches: PiiMatch[] = [];
  const seen = new Set<string>();

  for (const definition of createPatternDefinitions()) {
    if (!enabled.has(definition.presetKey)) {
      continue;
    }
    for (const match of text.matchAll(definition.regex)) {
      let matched = match[0];
      if (definition.getValidMatchText) {
        const validMatch = definition.getValidMatchText(matched);
        if (!validMatch) {
          continue;
        }
        matched = validMatch;
      } else if (definition.validate && !definition.validate(matched)) {
        continue;
      }
      const start = match.index;
      const end = start + matched.length;
      const key = `${definition.presetKey}:${start}:${end}`;
      if (seen.has(key)) {
        continue;
      }
      seen.add(key);
      matches.push({ presetKey: definition.presetKey, start, end, text: matched });
    }
  }

  matches.sort((a, b) => a.start - b.start || a.end - b.end);
  return matches;
};
