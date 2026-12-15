import { describe, expect, test } from "vitest";

import { findPiiMatches } from "./pii-patterns";
import type { SmartBlurPresetKey } from "@/models";

const presetsFor = (...keys: SmartBlurPresetKey[]) => keys;

const textsFor = (text: string, ...keys: SmartBlurPresetKey[]) =>
  findPiiMatches(text, presetsFor(...keys)).map((match) => match.text);

describe("findPiiMatches email addresses", () => {
  test("finds literal email addresses with a range", () => {
    const text = "Contact john.doe+dev@example.co.uk now";
    const matches = findPiiMatches(text, ["emailAddresses"]);

    expect(matches).toHaveLength(1);
    expect(matches[0]?.text).toBe("john.doe+dev@example.co.uk");
    expect(text.slice(matches[0]?.start, matches[0]?.end)).toBe(matches[0]?.text);
  });

  test("rejects obfuscated and incomplete addresses", () => {
    expect(textsFor("john.doe [at] example dot com", "emailAddresses")).toEqual([]);
    expect(textsFor("john.doe@example", "emailAddresses")).toEqual([]);
    expect(textsFor("john.doe@example.c", "emailAddresses")).toEqual([]);
    expect(textsFor("@example.com", "emailAddresses")).toEqual([]);
  });
});

describe("findPiiMatches phone numbers", () => {
  test("finds international, parenthesised and separated numbers", () => {
    expect(textsFor("Call +1 415 555 0132 today", "phoneNumbers")).toContain("+1 415 555 0132");
    expect(textsFor("Call +44 20 7946 0958 today", "phoneNumbers")).toContain("+44 20 7946 0958");
    expect(textsFor("Call (415) 555-0132 today", "phoneNumbers")).toContain("(415) 555-0132");
    expect(textsFor("Call 415-555-0132 today", "phoneNumbers")).toContain("415-555-0132");
    expect(textsFor("Call 415.555.0132 today", "phoneNumbers")).toContain("415.555.0132");
    expect(textsFor("Call 555-0132 today", "phoneNumbers")).toContain("555-0132");
  });

  test("rejects plain digit runs, dates, versions and IP addresses", () => {
    expect(textsFor("Order 1234567 shipped", "phoneNumbers")).toEqual([]);
    expect(textsFor("On 2026-12-15 we shipped", "phoneNumbers")).toEqual([]);
    expect(textsFor("Version 1.2.3 released", "phoneNumbers")).toEqual([]);
    expect(textsFor("Host 192.168.1.1 down", "phoneNumbers")).toEqual([]);
    expect(textsFor("Code 12-34 entered", "phoneNumbers")).toEqual([]);
    expect(textsFor("Year 2026 ended", "phoneNumbers")).toEqual([]);
  });
});

describe("findPiiMatches API keys", () => {
  test("finds keys anchored to known prefixes and shapes", () => {
    const awsKey = ["AKIA", "IOSFODNN7EXAMPLE"].join("");
    expect(textsFor(awsKey, "apiKeys")).toEqual([awsKey]);

    const githubClassicKey = ["ghp_", "1234567890abcdefghijklmnopqrstuvwxyz"].join("");
    expect(textsFor(githubClassicKey, "apiKeys")).toEqual([githubClassicKey]);

    const githubFineGrainedKey = ["github_pat_", "11ABCDEFG0aBcDeFgHiJkLmNoPqRsTuVwXyZ"].join("");
    expect(textsFor(githubFineGrainedKey, "apiKeys").length).toBe(1);

    const slackKey = ["xoxb", "123456789012-AbCdEfGhIjKlMnOp"].join("-");
    expect(textsFor(slackKey, "apiKeys")).toEqual([slackKey]);

    const stripeKey = ["sk", "live", "51H7exampleKEYvalue0123456789"].join("_");
    expect(textsFor(stripeKey, "apiKeys")).toEqual([stripeKey]);

    const googleKey = ["AIza", "SyD1234567890abcdefghijklmnopqrstuv"].join("");
    expect(textsFor(googleKey, "apiKeys").length).toBe(1);

    const openAiKey = ["sk", "proj", "1234567890abcdefghijklmnopqrstuv"].join("-");
    expect(textsFor(openAiKey, "apiKeys")).toEqual([openAiKey]);
  });

  test("finds JWTs", () => {
    const jwt = [
      "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9",
      "eyJzdWIiOiIxMjM0NTY3ODkwIn0",
      "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
    ].join(".");
    expect(textsFor(`Bearer ${jwt}`, "apiKeys")).toEqual([jwt]);
  });

  test("rejects short tokens and plain words", () => {
    expect(textsFor("AKIA123", "apiKeys")).toEqual([]);
    expect(textsFor("ghp_short", "apiKeys")).toEqual([]);
    expect(textsFor("sk-live-short", "apiKeys")).toEqual([]);
    expect(textsFor("eyJh.eyJb.c", "apiKeys")).toEqual([]);
    expect(textsFor("hello world this is plain text", "apiKeys")).toEqual([]);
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
