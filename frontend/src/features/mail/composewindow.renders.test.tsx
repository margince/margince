/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { messageBox } from "../../design-system/richtext-testing";
import { installComposeClock, render, stubRoutes } from "./compose.testkit";
import { renderCounter } from "./composerenders.testkit";
import { ComposeWindow } from "./composewindow";

// Each primitive renders as it does in the app, and its renders are logged by label.
vi.mock(import("../../design-system/field"), async (importOriginal) => {
  const actual = await importOriginal();
  const { countedPart } = await import("./composerenders.testkit");
  return {
    ...actual,
    TextInput: countedPart("TextInput", actual.TextInput, (props) =>
      String(props.placeholder ?? ""),
    ),
  };
});
vi.mock(import("../../design-system/button"), async (importOriginal) => {
  const actual = await importOriginal();
  const { countedPart } = await import("./composerenders.testkit");
  return {
    ...actual,
    Button: countedPart("Button", actual.Button, (props) =>
      typeof props.children === "string" ? props.children : "",
    ),
  };
});
vi.mock(import("../../design-system/tokeninput"), async (importOriginal) => {
  const actual = await importOriginal();
  const { countedPart } = await import("./composerenders.testkit");
  return {
    ...actual,
    TokenInput: countedPart("TokenInput", actual.TokenInput, () => ""),
  };
});
vi.mock(import("../../design-system/select"), async (importOriginal) => {
  const actual = await importOriginal();
  const { countedPart } = await import("./composerenders.testkit");
  return {
    ...actual,
    Select: countedPart("Select", actual.Select, (props) =>
      String(props.placeholder ?? ""),
    ),
  };
});
vi.mock(import("../../design-system/popover"), async (importOriginal) => {
  const actual = await importOriginal();
  const { countedPart } = await import("./composerenders.testkit");
  return {
    ...actual,
    Popover: countedPart("Popover", actual.Popover, (props) =>
      String(props.className ?? ""),
    ),
  };
});
vi.mock(import("../../design-system/richtext"), async (importOriginal) => {
  const actual = await importOriginal();
  const { countedPart } = await import("./composerenders.testkit");
  return {
    ...actual,
    RichText: countedPart("RichText", actual.RichText, (props) => props.label),
  };
});

beforeEach(installComposeClock);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const KEYS = 20;

// The controls of the parts another field's keystroke must leave alone.
const RECIPIENTS = { part: "TokenInput" };
const SUBJECT = { part: "TextInput", label: "Subject" };
const DRAFT_TOOLBAR = [
  { part: "TextInput", label: "Purpose of the email" },
  { part: "Button", label: "Draft email" },
  { part: "Button", label: "Polish" },
  { part: "Button", label: "More formal" },
];
const WHY = { part: "Select", label: "Record a reason…" };
const SEND_MENU = { part: "Popover", label: "compose-sendmenu" };
const PAPERCLIP = { part: "Popover", label: "richtext-btn" };
const BODY = { part: "RichText", label: "Body" };

type Counted = Readonly<{ part: string; label?: string }>;

async function openComposer() {
  stubRoutes();
  const counter = renderCounter();
  render(
    <ComposeWindow
      entityType="contact"
      entityId="p-1"
      open
      onClose={vi.fn()}
    />,
  );
  await screen.findByLabelText("Subject");
  // The first word brings the rewrite verbs in, which is a change of its own.
  await typeInBody(0, 1);
  return counter;
}

// One input event per key, as the editor reports each one.
async function typeInBody(from: number, keys: number) {
  const editor = messageBox("Body");
  for (let typed = from + 1; typed <= from + keys; typed += 1) {
    await act(async () => {
      editor.innerHTML = `<p>${"a".repeat(typed)}</p>`;
      fireEvent.input(editor);
    });
  }
}

async function typeInSubject(keys: number) {
  const subject = screen.getByLabelText("Subject");
  for (let typed = 1; typed <= keys; typed += 1) {
    await act(async () => {
      fireEvent.change(subject, { target: { value: "s".repeat(typed) } });
    });
  }
}

// A counter that missed a part would read every keystroke as no render at all.
function expectEachCounted(
  counter: ReturnType<typeof renderCounter>,
  parts: readonly Counted[],
) {
  for (const { part, label } of parts) {
    expect(
      counter.count(part, label),
      `${part} ${label ?? ""}`,
    ).toBeGreaterThan(0);
  }
}

function expectNoneRendered(
  counter: ReturnType<typeof renderCounter>,
  parts: readonly Counted[],
) {
  for (const { part, label } of parts) {
    expect(counter.count(part, label), `${part} ${label ?? ""}`).toBe(0);
  }
}

const STILL = [RECIPIENTS, ...DRAFT_TOOLBAR, WHY, SEND_MENU, PAPERCLIP];

describe("a keystroke in the composer", () => {
  it("renders the body and leaves the recipients, the subject and the draft toolbar alone", async () => {
    const counter = await openComposer();
    expectEachCounted(counter, [...STILL, SUBJECT, BODY]);
    counter.restart();

    await typeInBody(1, KEYS);

    expect(counter.count(BODY.part, BODY.label)).toBeGreaterThanOrEqual(KEYS);
    expectNoneRendered(counter, [...STILL, SUBJECT]);
  });

  it("renders the subject and leaves the recipients and the draft toolbar alone", async () => {
    const counter = await openComposer();
    counter.restart();

    await typeInSubject(KEYS);

    expect(counter.count(SUBJECT.part, SUBJECT.label)).toBeGreaterThanOrEqual(
      KEYS,
    );
    expectNoneRendered(counter, STILL);
  });
});
