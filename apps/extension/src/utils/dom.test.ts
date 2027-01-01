// @vitest-environment jsdom
import { beforeEach, describe, expect, test } from "vitest";

import {
  getCaptureAction,
  getEventTargetElement,
  isConcealedSelect,
  isSensitiveField,
  isSensitiveTextField,
} from "./dom";

const createInput = (attributes: Record<string, string> = {}) => {
  const input = document.createElement("input");
  for (const [name, value] of Object.entries(attributes)) {
    input.setAttribute(name, value);
  }
  document.body.append(input);
  return input;
};

beforeEach(() => {
  document.body.innerHTML = "";
});

describe("isSensitiveField", () => {
  test("detects password inputs", () => {
    expect(isSensitiveField(createInput({ type: "password" }))).toBe(true);
  });

  test("detects sensitive autocomplete tokens", () => {
    expect(isSensitiveField(createInput({ autocomplete: "current-password" }))).toBe(true);
    expect(isSensitiveField(createInput({ autocomplete: "shipping cc-number" }))).toBe(true);
    expect(isSensitiveField(createInput({ autocomplete: "one-time-code" }))).toBe(true);
  });

  test.each([
    ["name", "password"],
    ["id", "user-passcode"],
    ["placeholder", "Enter your PIN"],
    ["aria-label", "Credit card number"],
    ["name", "cardNumber"],
  ])("detects sensitive %s hints", (attribute, value) => {
    expect(isSensitiveField(createInput({ [attribute]: value }))).toBe(true);
  });

  test.each(["username", "email", "tokenize", "search"])(
    "does not flag non-sensitive hints",
    (value) => {
      expect(isSensitiveField(createInput({ name: value, id: value, placeholder: value }))).toBe(
        false,
      );
    },
  );

  test.each([
    ["button", "Show password"],
    ["a", "forgot-password"],
    ["label", "one-time-code"],
  ])("keeps clicks capturable on %s elements that cannot hold typed text", (tagName, hint) => {
    const element = document.createElement(tagName);
    element.setAttribute("id", hint);
    element.setAttribute("aria-label", hint);
    document.body.append(element);

    expect(isSensitiveField(element)).toBe(true);
    expect(isSensitiveTextField(element)).toBe(false);
    expect(getCaptureAction(new MouseEvent("click"), element)).toBe("click");
  });

  test("keeps toggle input clicks capturable", () => {
    const checkbox = createInput({ type: "checkbox", name: "showPassword" });

    expect(isSensitiveTextField(checkbox)).toBe(false);
    expect(getCaptureAction(new MouseEvent("click"), checkbox)).toBe("click");
  });

  test("flags every text entry field with sensitive hints", () => {
    const textarea = document.createElement("textarea");
    textarea.setAttribute("name", "passphrase");
    document.body.append(textarea);

    const editable = document.createElement("div");
    Object.defineProperty(editable, "isContentEditable", { value: true });
    editable.setAttribute("aria-label", "One-time code");
    document.body.append(editable);

    expect(isSensitiveTextField(textarea)).toBe(true);
    expect(isSensitiveTextField(editable)).toBe(true);
    expect(getCaptureAction(new MouseEvent("click"), textarea)).toBeNull();
    expect(getCaptureAction(new KeyboardEvent("keydown", { key: "a" }), editable)).toBeNull();
  });

  test("ignores missing elements", () => {
    expect(isSensitiveField(null)).toBe(false);
    expect(isSensitiveTextField(null)).toBe(false);
  });
});

describe("getCaptureAction", () => {
  test("returns null for sensitive clicks, keydowns and blur", () => {
    const input = createInput({ type: "password" });

    expect(getCaptureAction(new MouseEvent("click"), input)).toBeNull();
    expect(getCaptureAction(new KeyboardEvent("keydown", { key: "a" }), input)).toBeNull();
    expect(getCaptureAction(new FocusEvent("blur"), input)).toBeNull();
  });

  test("returns input for a visible native select with tabindex -1", () => {
    const select = document.createElement("select");
    select.setAttribute("tabindex", "-1");
    document.body.append(select);

    expect(isConcealedSelect(select)).toBe(false);
    expect(getCaptureAction(new Event("change"), select)).toBe("input");
  });

  test("returns null for a blur on a normal input", () => {
    const input = createInput();

    expect(getCaptureAction(new FocusEvent("blur"), input)).toBeNull();
  });

  test("returns input for a select change", () => {
    const select = document.createElement("select");
    document.body.append(select);

    expect(getCaptureAction(new Event("change"), select)).toBe("input");
    expect(isConcealedSelect(select)).toBe(false);
  });

  test("returns null for a change on a concealed native select", () => {
    const select = document.createElement("select");
    select.setAttribute("aria-hidden", "true");
    select.setAttribute("tabindex", "-1");
    document.body.append(select);

    expect(isConcealedSelect(select)).toBe(true);
    expect(getCaptureAction(new Event("change"), select)).toBeNull();
  });

  test("returns null for an aria-hidden native select without a tabindex", () => {
    const select = document.createElement("select");
    select.setAttribute("aria-hidden", "true");
    document.body.append(select);

    expect(isConcealedSelect(select)).toBe(true);
    expect(getCaptureAction(new Event("change"), select)).toBeNull();
  });

  test("keeps click and typing classification for normal fields", () => {
    const input = createInput();

    expect(getCaptureAction(new MouseEvent("click"), input)).toBe("click");
    expect(getCaptureAction(new KeyboardEvent("keydown", { key: "a" }), input)).toBe("input");
  });
});

describe("getEventTargetElement", () => {
  test("includes value for normal inputs", () => {
    const input = createInput({ name: "username" });
    input.value = "jane";

    expect(getEventTargetElement(input)).toMatchObject({
      name: "username",
      value: "jane",
    });
  });

  test("omits value for every sensitive field", () => {
    const password = createInput({ type: "password" });
    password.value = "hunter2";
    const card = createInput({ autocomplete: "cc-number" });
    card.value = "4242424242424242";

    expect(getEventTargetElement(password)?.value).toBeUndefined();
    expect(getEventTargetElement(card)?.value).toBeUndefined();
  });
});
