/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { stubClipboard, stubDeferredClipboard } from "./clipboard-testing";
import {
  CopyAction,
  CopyableRow,
  CopyableText,
  useClipboardCopy,
} from "./clipboardcopy";

const LABELS = {
  copy: "Copy link",
  copied: "Copied",
  remedy: "Copy failed. Select the link in the field and copy it manually.",
} as const;

afterEach(cleanup);

/**
 * A caller, wired the way the real ones are: the label on the button, the
 * notice wherever the screen keeps its notices.
 *
 * The text is state rather than a prop so a test can change what is on offer
 * WITHOUT remounting — a remount resets the hook and would prove nothing about
 * a claim going stale.
 */
function CopyProbe({ initial }: Readonly<{ initial: string }>) {
  const [text, setText] = useState(initial);
  const copy = useClipboardCopy(text, LABELS);
  return (
    <>
      <button type="button" onClick={copy.copy}>
        {copy.label}
      </button>
      <button type="button" onClick={() => setText(`${text}!`)}>
        Edit the text
      </button>
      {copy.notice}
    </>
  );
}

function renderProbe(initial: string) {
  render(
    <LocaleProvider initial="en">
      <CopyProbe initial={initial} />
    </LocaleProvider>,
  );
}

describe("useClipboardCopy", () => {
  it("hands the text over and then says it has been copied", async () => {
    const user = userEvent.setup();
    const clipboard = stubClipboard("accepts");
    renderProbe("the-link");

    await user.click(screen.getByRole("button", { name: "Copy link" }));

    expect(await screen.findByRole("button", { name: "Copied" })).toBeTruthy();
    expect(clipboard.written).toEqual(["the-link"]);
  });

  it("says so rather than throwing where the browser offers no clipboard", async () => {
    // The deployment this case is about is a plain-http installation, where
    // `navigator.clipboard` is undefined and asking it for `writeText` throws
    // before any rejection handler could run.
    const user = userEvent.setup();
    stubClipboard("absent");
    renderProbe("the-link");

    await user.click(screen.getByRole("button", { name: "Copy link" }));

    expect(await screen.findByText(/clipboard access denied/i)).toBeTruthy();
    expect(screen.getByText(LABELS.remedy)).toBeTruthy();
    // Still offering the verb: the button that did nothing must not go on to
    // claim it worked.
    expect(screen.getByRole("button", { name: "Copy link" })).toBeTruthy();
  });

  it("says so where the clipboard is there and refuses the write", async () => {
    const user = userEvent.setup();
    stubClipboard("refuses");
    renderProbe("the-link");

    await user.click(screen.getByRole("button", { name: "Copy link" }));

    expect(await screen.findByText(/clipboard access denied/i)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Copy link" })).toBeTruthy();
  });

  it("stops claiming Copied once the text on screen is no longer the text copied", async () => {
    // The clipboard still holds the OLD text. A button that went on saying
    // Copied would be describing something the reader can no longer paste.
    const user = userEvent.setup();
    stubClipboard("accepts");
    renderProbe("the-link");

    await user.click(screen.getByRole("button", { name: "Copy link" }));
    await screen.findByRole("button", { name: "Copied" });
    await user.click(screen.getByRole("button", { name: "Edit the text" }));

    expect(screen.getByRole("button", { name: "Copy link" })).toBeTruthy();
  });

  it("keeps the failure notice while the reader edits the text", async () => {
    // The remedy is to copy the text by hand, so editing it must not hide how.
    const user = userEvent.setup();
    stubClipboard("refuses");
    renderProbe("the-link");
    await user.click(screen.getByRole("button", { name: "Copy link" }));
    await screen.findByText(/clipboard access denied/i);

    await user.click(screen.getByRole("button", { name: "Edit the text" }));

    expect(screen.getByText(/clipboard access denied/i)).toBeTruthy();
  });

  it("takes the notice away as soon as the next attempt starts", async () => {
    const user = userEvent.setup();
    stubClipboard("refuses");
    renderProbe("the-link");
    await user.click(screen.getByRole("button", { name: "Copy link" }));
    await screen.findByText(/clipboard access denied/i);

    const deferred = stubDeferredClipboard();
    await user.click(screen.getByRole("button", { name: "Copy link" }));

    expect(deferred.writes).toHaveLength(1);
    expect(screen.queryByText(/clipboard access denied/i)).toBeNull();
    deferred.restore();
  });

  it("takes the notice away once a later attempt lands", async () => {
    const user = userEvent.setup();
    stubClipboard("refuses");
    renderProbe("the-link");
    await user.click(screen.getByRole("button", { name: "Copy link" }));
    await screen.findByText(/clipboard access denied/i);

    // The browser changes its mind mid-case; teardown unwinds both stubs.
    stubClipboard("accepts");
    await user.click(screen.getByRole("button", { name: "Copy link" }));

    expect(await screen.findByRole("button", { name: "Copied" })).toBeTruthy();
    expect(screen.queryByText(/clipboard access denied/i)).toBeNull();
  });

  it("ignores a write a later press has already overtaken", async () => {
    // Two presses are two writes, and they can settle in either order. A
    // rejection arriving after a success used to draw the failure notice over a
    // copy that had worked, and to retract a Copied the reader had already read.
    const user = userEvent.setup();
    const deferred = stubDeferredClipboard();
    renderProbe("the-link");
    const button = screen.getByRole("button", { name: "Copy link" });

    await user.click(button);
    await user.click(button);
    expect(deferred.writes).toHaveLength(2);
    deferred.writes[1].resolve();
    await screen.findByRole("button", { name: "Copied" });
    deferred.writes[0].reject();

    await waitFor(() =>
      expect(screen.queryByText(/clipboard access denied/i)).toBeNull(),
    );
    expect(screen.getByRole("button", { name: "Copied" })).toBeTruthy();
    deferred.restore();
  });
});

function OfferedLink() {
  const copy = useClipboardCopy("the-link", LABELS);
  return (
    <>
      <CopyableText text="the-link" label="Room link" />
      <button type="button" onClick={copy.copy}>
        {copy.label}
      </button>
      {copy.notice}
    </>
  );
}

describe("CopyableText", () => {
  it("is reached by Shift+Tab from the button, with its text selected, once a copy is refused", async () => {
    const user = userEvent.setup();
    stubClipboard("absent");
    render(
      <LocaleProvider initial="en">
        <OfferedLink />
      </LocaleProvider>,
    );

    await user.click(screen.getByRole("button", { name: "Copy link" }));
    await screen.findByText(LABELS.remedy);
    await user.tab({ shift: true });

    expect(screen.getByRole("textbox", { name: "Room link" })).toHaveFocus();
    expect(document.getSelection()?.toString()).toBe("the-link");
  });

  it("is a named stop in the tab order that selects all of its text on focus", async () => {
    const user = userEvent.setup();
    render(
      <CopyableText text="https://crm.example.test/#/set?k=1" label="Link" />,
    );

    await user.tab();

    const text = screen.getByRole("textbox", { name: "Link" });
    expect(document.activeElement).toBe(text);
    expect(document.getSelection()?.toString()).toBe(
      "https://crm.example.test/#/set?k=1",
    );
  });
});

function OfferedRow({
  button,
  action,
}: Readonly<{
  button?: Readonly<{ text?: string; name?: string }>;
  action?: ReactNode;
}>) {
  const copy = useClipboardCopy("the-link", LABELS);
  return (
    <CopyableRow
      text="the-link"
      label="Room link"
      copy={copy}
      testId="room-link"
      button={button}
      action={action}
    />
  );
}

describe("CopyableRow", () => {
  it("copies its text from its button, whose word turns to Copied", async () => {
    const user = userEvent.setup();
    const clipboard = stubClipboard("accepts");
    render(
      <LocaleProvider initial="en">
        <OfferedRow />
      </LocaleProvider>,
    );

    await user.click(screen.getByTestId("room-link-copy"));

    expect(await screen.findByRole("button", { name: "Copied" })).toBeTruthy();
    expect(clipboard.written).toEqual(["the-link"]);
    clipboard.restore();
  });

  it("puts a refusal under the value and its button, not between them", async () => {
    const user = userEvent.setup();
    stubClipboard("absent");
    render(
      <LocaleProvider initial="en">
        <OfferedRow />
      </LocaleProvider>,
    );

    await user.click(screen.getByRole("button", { name: "Copy link" }));
    const notice = await screen.findByText(LABELS.remedy);

    const line = screen.getByTestId("room-link").parentElement;
    expect(line?.contains(screen.getByTestId("room-link-copy"))).toBe(true);
    expect(line?.contains(notice)).toBe(false);
  });

  it("says the caller's word and name on its button when the screen gives them", () => {
    render(
      <LocaleProvider initial="en">
        <OfferedRow button={{ text: "Copy", name: "Copy the room link" }} />
      </LocaleProvider>,
    );

    const button = screen.getByRole("button", { name: "Copy the room link" });
    expect(button.textContent).toBe("Copy");
  });

  it("puts a second verb on the value's line, after Copy", () => {
    render(
      <LocaleProvider initial="en">
        <OfferedRow action={<button type="button">Cancel</button>} />
      </LocaleProvider>,
    );

    expect(
      screen.getAllByRole("button").map((button) => button.textContent),
    ).toEqual(["Copy link", "Cancel"]);
    expect(screen.getByTestId("room-link").parentElement).toContainElement(
      screen.getByRole("button", { name: "Cancel" }),
    );
  });
});

it("reads a lazy report only on copy and cancels it when its identity changes", async () => {
  const user = userEvent.setup();
  const clipboard = stubClipboard("accepts");
  let complete: (value: string) => void = () => {
    throw new Error("Report not requested");
  };
  const read = vi.fn(
    () =>
      new Promise<string>((resolve) => {
        complete = resolve;
      }),
  );
  function ReportProbe({ identity }: Readonly<{ identity: string }>) {
    const copy = useClipboardCopy(
      { key: identity, read },
      { ...LABELS, pending: "Reading report" },
    );
    return (
      <button type="button" onClick={copy.copy}>
        {copy.label}
      </button>
    );
  }
  const view = render(
    <LocaleProvider initial="en">
      <ReportProbe identity="reader-a" />
    </LocaleProvider>,
  );
  expect(read).not.toHaveBeenCalled();
  await user.click(screen.getByRole("button", { name: "Copy link" }));
  expect(screen.getByRole("button", { name: "Reading report" })).toBeTruthy();
  view.rerender(
    <LocaleProvider initial="en">
      <ReportProbe identity="reader-b" />
    </LocaleProvider>,
  );
  await act(async () => complete("private diagnostic"));
  expect(clipboard.written).toEqual([]);
  view.rerender(
    <LocaleProvider initial="en">
      <ReportProbe identity="reader-a" />
    </LocaleProvider>,
  );
  expect(screen.getByRole("button", { name: "Copy link" })).toBeTruthy();
  view.rerender(
    <LocaleProvider initial="en">
      <ReportProbe identity="reader-b" />
    </LocaleProvider>,
  );
  await user.click(screen.getByRole("button", { name: "Copy link" }));
  await act(async () => complete("current diagnostic"));
  expect(clipboard.written).toEqual(["current diagnostic"]);
});

it("removes an old report and its failure notice when the report identity changes", async () => {
  const user = userEvent.setup();
  stubClipboard("refuses");
  function ReportProbe({ identity }: Readonly<{ identity: string }>) {
    const copy = useClipboardCopy(
      { key: identity, read: async () => `${identity} report` },
      LABELS,
    );
    return (
      <>
        <button type="button" onClick={copy.copy}>
          {copy.label}
        </button>
        {copy.notice}
        {copy.preparedText && (
          <CopyableText text={copy.preparedText} label="Prepared report" />
        )}
      </>
    );
  }
  const view = render(
    <LocaleProvider initial="en">
      <ReportProbe identity="old" />
    </LocaleProvider>,
  );
  await user.click(screen.getByRole("button", { name: "Copy link" }));
  await screen.findByText(/clipboard access denied/i);
  expect(
    screen.getByRole("textbox", { name: "Prepared report" }).textContent,
  ).toBe("old report");
  view.rerender(
    <LocaleProvider initial="en">
      <ReportProbe identity="new" />
    </LocaleProvider>,
  );
  expect(screen.queryByRole("textbox", { name: "Prepared report" })).toBeNull();
  expect(screen.queryByText(/clipboard access denied/i)).toBeNull();
});

it("does not carry a lazy-report failure into a string copy control", async () => {
  const user = userEvent.setup();
  stubClipboard("refuses");
  function Probe({ lazy }: Readonly<{ lazy: boolean }>) {
    const copy = useClipboardCopy(
      lazy ? { key: "report", read: async () => "report" } : "report",
      LABELS,
    );
    return (
      <>
        <button type="button" onClick={copy.copy}>
          {copy.label}
        </button>
        {copy.notice}
      </>
    );
  }
  const view = render(
    <LocaleProvider initial="en">
      <Probe lazy />
    </LocaleProvider>,
  );
  await user.click(screen.getByRole("button", { name: "Copy link" }));
  await screen.findByText(/clipboard access denied/i);
  view.rerender(
    <LocaleProvider initial="en">
      <Probe lazy={false} />
    </LocaleProvider>,
  );
  expect(screen.queryByText(/clipboard access denied/i)).toBeNull();
});

it("clears the old report when another read of the same report fails", async () => {
  const user = userEvent.setup();
  stubClipboard("refuses");
  const read = vi
    .fn()
    .mockResolvedValueOnce("old evidence")
    .mockRejectedValueOnce(new Error("read failed"));
  function Probe() {
    const copy = useClipboardCopy({ key: "same report", read }, LABELS);
    return (
      <>
        <button type="button" onClick={copy.copy}>
          {copy.label}
        </button>
        {copy.preparedText && (
          <CopyableText text={copy.preparedText} label="Prepared report" />
        )}
        {copy.notice}
      </>
    );
  }
  render(
    <LocaleProvider initial="en">
      <Probe />
    </LocaleProvider>,
  );
  await user.click(screen.getByRole("button", { name: "Copy link" }));
  expect(
    (await screen.findByRole("textbox", { name: "Prepared report" }))
      .textContent,
  ).toBe("old evidence");
  await user.click(screen.getByRole("button", { name: "Copy link" }));
  await waitFor(() => expect(read).toHaveBeenCalledTimes(2));
  expect(screen.queryByRole("textbox", { name: "Prepared report" })).toBeNull();
});

it("copies the visible field on touch hold and preserves the mouse menu", async () => {
  const clipboard = stubClipboard("accepts");
  render(
    <LocaleProvider initial="en">
      <CopyAction text="Design" labels={LABELS}>
        <span>Design</span>
      </CopyAction>
    </LocaleProvider>,
  );
  const field = screen.getByText("Design");
  const menu = (pointerType: string) =>
    new PointerEvent("contextmenu", {
      pointerType,
      bubbles: true,
      cancelable: true,
    });
  expect(fireEvent(field, menu("mouse"))).toBe(true);
  expect(clipboard.written).toEqual([]);
  expect(fireEvent(field, menu("touch"))).toBe(false);
  expect(await screen.findByRole("button", { name: "Copied" })).toBeTruthy();
  expect(clipboard.written).toEqual(["Design"]);
});
