import { describe, expect, test } from "vitest";

import { findPiiMatches } from "./pii-patterns";
import type { SmartBlurPresetKey } from "@/models";

const textsFor = (text: string, ...keys: SmartBlurPresetKey[]) =>
  findPiiMatches(text, keys).map((match) => match.text);

type PatternCase = {
  name: string;
  text: string;
  expected: string[];
};

const awsKey = ["AKIA", "IOSFODNN7EXAMPLE"].join("");
const githubClassicKey = ["ghp_", "1234567890abcdefghijklmnopqrstuvwxyz"].join("");
const githubFineGrainedKey = ["github_pat_", "11ABCDEFG0aBcDeFgHiJkLmNoPqRsTuVwXyZ"].join("");
const slackKey = ["xoxb", "123456789012-AbCdEfGhIjKlMnOp"].join("-");
const stripeKey = ["sk", "live", "51H7exampleKEYvalue0123456789"].join("_");
const googleKey = ["AIza", "SyD1234567890abcdefghijklmnopqrstuv"].join("");
const openAiKey = ["sk", "proj", "1234567890abcdefghijklmnopqrstuv"].join("-");
const jwt = [
  "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9",
  "eyJzdWIiOiIxMjM0NTY3ODkwIn0",
  "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
].join(".");

const emailCases: PatternCase[] = [
  {
    name: "finds a literal email address",
    text: "Contact john.doe+dev@example.co.uk now",
    expected: ["john.doe+dev@example.co.uk"],
  },
  { name: "rejects an obfuscated address", text: "john.doe [at] example dot com", expected: [] },
  { name: "rejects an address without a TLD", text: "john.doe@example", expected: [] },
  { name: "rejects a one-character TLD", text: "john.doe@example.c", expected: [] },
  { name: "rejects a missing local part", text: "@example.com", expected: [] },
  { name: "rejects a long non-email token quickly", text: "a.".repeat(16000), expected: [] },
];

const phoneCases: PatternCase[] = [
  {
    name: "finds an international number with a country code",
    text: "Call +1 415 555 0132 today",
    expected: ["+1 415 555 0132"],
  },
  {
    name: "finds a UK international number",
    text: "Call +44 20 7946 0958 today",
    expected: ["+44 20 7946 0958"],
  },
  {
    name: "finds a parenthesised area code",
    text: "Call (415) 555-0132 today",
    expected: ["(415) 555-0132"],
  },
  {
    name: "finds a hyphen-separated number",
    text: "Call 415-555-0132 today",
    expected: ["415-555-0132"],
  },
  {
    name: "finds a dot-separated number",
    text: "Call 415.555.0132 today",
    expected: ["415.555.0132"],
  },
  {
    name: "finds a seven-digit separated number",
    text: "Call 555-0132 today",
    expected: ["555-0132"],
  },
  {
    name: "finds a number ending a sentence with a period",
    text: "Call 415-555-0132.",
    expected: ["415-555-0132"],
  },
  {
    name: "finds a number followed by a comma",
    text: "Call 415-555-0132, then hang up",
    expected: ["415-555-0132"],
  },
  {
    name: "finds an international number with a six-digit final group",
    text: "Call +44 7777 338968 today",
    expected: ["+44 7777 338968"],
  },
  {
    name: "finds a national number with a six-digit final group",
    text: "Call 07777 338968 today",
    expected: ["07777 338968"],
  },
  {
    name: "finds a six-digit final group followed by a comma",
    text: "Call +44 7777 338968, then hang up",
    expected: ["+44 7777 338968"],
  },
  {
    name: "finds a six-digit final group ending a sentence",
    text: "Call +44 7777 338968.",
    expected: ["+44 7777 338968"],
  },
  {
    name: "finds a number before a separate five-digit group",
    text: "Call +1 415 555 0132 24680 today",
    expected: ["+1 415 555 0132"],
  },
  {
    name: "finds a number before a short count",
    text: "Call 415-555-0132 2 lines today",
    expected: ["415-555-0132"],
  },
  {
    name: "finds a parenthesised number before a separate digit run",
    text: "Call (415) 555-0132 1234567 today",
    expected: ["(415) 555-0132"],
  },
  {
    name: "finds a number before a numeric sentence",
    text: "Call 415-555-0132. 2026 figures are out",
    expected: ["415-555-0132"],
  },
  {
    name: "finds a number before a six-digit code in the next sentence",
    text: "Call +1 415 555 0132. 123456 is the code",
    expected: ["+1 415 555 0132"],
  },
  {
    name: "rejects an overlong final group",
    text: "Call +44 7777 3389681 today",
    expected: [],
  },
  {
    name: "rejects a five-digit first group without a leading zero",
    text: "Order 12345 678901 shipped",
    expected: [],
  },
  { name: "rejects a decimal continuation", text: "Total 415-555-0132.5 recorded", expected: [] },
  { name: "rejects a plain digit run", text: "Order 1234567 shipped", expected: [] },
  { name: "rejects a date", text: "On 2026-12-15 we shipped", expected: [] },
  { name: "rejects a version number", text: "Version 1.2.3 released", expected: [] },
  { name: "rejects an IP address", text: "Host 192.168.1.1 down", expected: [] },
  { name: "rejects too few digits", text: "Code 12-34 entered", expected: [] },
  { name: "rejects a bare year", text: "Year 2026 ended", expected: [] },
];

const apiKeyCases: PatternCase[] = [
  { name: "finds an AWS access key id", text: awsKey, expected: [awsKey] },
  { name: "finds a GitHub classic token", text: githubClassicKey, expected: [githubClassicKey] },
  {
    name: "finds a GitHub fine-grained token",
    text: githubFineGrainedKey,
    expected: [githubFineGrainedKey],
  },
  { name: "finds a Slack token", text: slackKey, expected: [slackKey] },
  { name: "finds a Stripe secret key", text: stripeKey, expected: [stripeKey] },
  { name: "finds a Google API key", text: googleKey, expected: [googleKey] },
  { name: "finds an OpenAI API key", text: openAiKey, expected: [openAiKey] },
  { name: "finds a JWT", text: `Bearer ${jwt}`, expected: [jwt] },
  { name: "rejects a short AWS-like token", text: "AKIA123", expected: [] },
  { name: "rejects a short GitHub-like token", text: "ghp_short", expected: [] },
  { name: "rejects a short OpenAI-like token", text: "sk-live-short", expected: [] },
  { name: "rejects a short JWT-like token", text: "eyJh.eyJb.c", expected: [] },
  { name: "rejects plain words", text: "hello world this is plain text", expected: [] },
];

describe("findPiiMatches email addresses", () => {
  test("returns the match range for a literal email address", () => {
    const text = "Contact john.doe+dev@example.co.uk now";
    const matches = findPiiMatches(text, ["emailAddresses"]);

    expect(matches).toHaveLength(1);
    expect(matches[0]?.text).toBe("john.doe+dev@example.co.uk");
    expect(text.slice(matches[0]?.start, matches[0]?.end)).toBe(matches[0]?.text);
  });

  test.each(emailCases)("$name", ({ text, expected }) => {
    expect(textsFor(text, "emailAddresses")).toEqual(expected);
  });
});

describe("findPiiMatches phone numbers", () => {
  test.each(phoneCases)("$name", ({ text, expected }) => {
    expect(textsFor(text, "phoneNumbers")).toEqual(expected);
  });
});

describe("findPiiMatches API keys", () => {
  test.each(apiKeyCases)("$name", ({ text, expected }) => {
    expect(textsFor(text, "apiKeys")).toEqual(expected);
  });
});

describe("findPiiMatches preset filtering", () => {
  test("only returns enabled presets", () => {
    const text = "john.doe@example.com +1 415 555 0132";
    expect(findPiiMatches(text, ["emailAddresses"]).map((m) => m.presetKey)).toEqual([
      "emailAddresses",
    ]);
    expect(findPiiMatches(text, []).length).toBe(0);
  });
});
