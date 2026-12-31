/** @vitest-environment happy-dom */
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { EvidenceMark } from "./evidencemark";
import { Heading } from "./heading";
import { armHoverIntent } from "./hoverintent-testing";
import { Modal } from "./modal";

// Hover intent is inert here unless a case arms it (vitest.setup.ts), so a
// click alone decides whether the panel is open. The cases that arm it wait for
// the settle and leave the trigger before they end.
//
// The one provenance affordance. What it has to get right:
//
//   - a value a CONTACT typed carries no mark, or the underline stops meaning
//     "this was derived" and starts meaning nothing;
//   - the receipts are reachable by keyboard, and Escape gives focus back;
//   - the quoted source text is presented as a quote, never as our own words.

afterEach(cleanup);

function show(ui: React.ReactNode) {
  return render(<LocaleProvider initial="en">{ui}</LocaleProvider>);
}

describe("evidence mark", () => {
  it("opens the meeting a value was read from, and closes the receipt", async () => {
    const user = userEvent.setup();
    const openOrigin = vi.fn();
    show(
      <EvidenceMark
        value="Through resellers"
        source={{
          provenance: { kind: "agent", agent: "capture" },
          origin: "From a meeting on 12 Nov 2026",
          openOrigin,
        }}
      />,
    );
    const trigger = screen.getByRole("button", { name: /Through resellers/ });
    await user.click(trigger);
    await user.click(
      await screen.findByRole("button", {
        name: "From a meeting on 12 Nov 2026",
      }),
    );
    expect(openOrigin).toHaveBeenCalledOnce();
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
  });

  it("names a meeting the reader may not open as plain text", async () => {
    const user = userEvent.setup();
    show(
      <EvidenceMark
        value="Through resellers"
        source={{
          provenance: { kind: "agent", agent: "capture" },
          origin: "From a meeting on 12 Nov 2026",
        }}
      />,
    );
    await user.click(screen.getByRole("button", { name: /Through resellers/ }));
    await screen.findByText("From a meeting on 12 Nov 2026");
    expect(
      screen.queryByRole("button", { name: "From a meeting on 12 Nov 2026" }),
    ).toBeNull();
  });

  it("marks a derived value and shows where it came from", async () => {
    const user = userEvent.setup();
    show(
      <EvidenceMark
        value="Fleet retrofits without downtime"
        source={{
          provenance: { kind: "agent", agent: "capture" },
          confidence: "high",
          snippet: "We retrofit fleets without downtime",
          sourceUrl: "https://brandt.example",
          at: "1 Jul 2026",
        }}
      />,
    );

    const trigger = screen.getByRole("button", {
      name: /Fleet retrofits without downtime/,
    });
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    await user.click(trigger);

    await waitFor(() => {
      expect(trigger.getAttribute("aria-expanded")).toBe("true");
    });
    const panel = await screen.findByRole("region", {
      name: /Where “Fleet retrofits without downtime” came from/,
    });
    expect(panel.textContent).toContain("We retrofit fleets without downtime");
    expect(panel.textContent).toContain(
      englishCopy["evidence.confidence.high"],
    );
    expect(
      within(panel)
        .getByRole("link", { name: "brandt.example" })
        .getAttribute("href"),
    ).toBe("https://brandt.example/");
    expect(panel.textContent).toContain("Read on 1 Jul 2026");
    // The snippet is quoted markup, so it never reads as the product's own
    // words about the account.
    expect(panel.querySelector("blockquote")).toBeTruthy();
  });

  it("leaves a human-typed value unmarked", () => {
    show(<EvidenceMark value="Brandt Automotive GmbH" source={undefined} />);
    expect(screen.getByText("Brandt Automotive GmbH")).toBeTruthy();
    // No trigger at all: an underline on every value would teach the reader
    // that the underline means nothing.
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("closes on Escape and hands focus back to the value", async () => {
    const user = userEvent.setup();
    show(
      <EvidenceMark
        value="1998"
        source={{
          provenance: { kind: "agent", agent: "capture" },
          snippet: "Founded in 1998",
        }}
      />,
    );

    const trigger = screen.getByRole("button", { name: /1998/ });
    await user.click(trigger);
    await screen.findByRole("region");

    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("region")).toBeNull();
    });
    // Escape must not drop the reader at the top of the document.
    expect(document.activeElement).toBe(trigger);
  });

  it("leaves Escape to a dialog raised over it", async () => {
    const onDialogClose = vi.fn();
    const page = (dialogOpen: boolean) => (
      <LocaleProvider initial="en">
        <EvidenceMark
          value="1998"
          source={{
            provenance: { kind: "agent", agent: "capture" },
            snippet: "Founded in 1998",
          }}
        />
        <Modal
          open={dialogOpen}
          onClose={onDialogClose}
          labelledBy="edit"
          intent="form"
        >
          <Heading size="large" id="edit">
            Edit deal
          </Heading>
        </Modal>
      </LocaleProvider>
    );
    const user = userEvent.setup();
    const { rerender } = render(page(false));
    await user.click(screen.getByRole("button", { name: /1998/ }));
    rerender(page(true));

    await user.keyboard("{Escape}");

    expect(onDialogClose).toHaveBeenCalledOnce();
    expect(screen.getByText("Founded in 1998")).toBeTruthy();
  });

  it("offers no full-history link when there is nowhere to send the reader", async () => {
    const user = userEvent.setup();
    show(
      <EvidenceMark
        value="1998"
        source={{ provenance: { kind: "agent", agent: "capture" } }}
      />,
    );
    await user.click(screen.getByRole("button", { name: /1998/ }));
    // The PANEL FIRST, then the absence inside it. Asserting the link is gone
    // straight after the click passes just as well over a panel that never
    // opened, which is the one outcome this case must not read as success.
    await screen.findByRole("region");
    expect(screen.queryByText(englishCopy["evidence.fullHistory"])).toBeNull();
  });

  it("hands the reader through to the full history when one exists", async () => {
    const user = userEvent.setup();
    let opened = false;
    show(
      <EvidenceMark
        value="1998"
        source={{ provenance: { kind: "agent", agent: "capture" } }}
        onOpenHistory={() => {
          opened = true;
        }}
      />,
    );
    const trigger = screen.getByRole("button", { name: /1998/ });
    await user.click(trigger);
    await user.click(screen.getByText(englishCopy["evidence.fullHistory"]));

    expect(opened).toBe(true);
    // The panel closes on the way out, so the reader does not return to a
    // stale popover hanging over the surface they navigated to.
    await waitFor(() => {
      expect(screen.queryByRole("region")).toBeNull();
    });
  });

  it("moves focus into the panel's own control when a press opened it", async () => {
    const user = userEvent.setup();
    show(
      <EvidenceMark
        value="1998"
        source={{ provenance: { kind: "agent", agent: "capture" } }}
        onOpenHistory={() => {}}
      />,
    );
    await user.click(screen.getByRole("button", { name: /1998/ }));
    // Portalled to the body, the panel is no longer the trigger's next DOM
    // sibling, so a reader tabbing forward would otherwise land somewhere
    // else on the page entirely rather than on the one control the panel
    // offers.
    expect(document.activeElement).toBe(
      screen.getByText(englishCopy["evidence.fullHistory"]).closest("button"),
    );
  });

  it("leaves focus on the value when the panel opened under a settled pointer", async () => {
    armHoverIntent();
    show(
      <EvidenceMark
        value="1998"
        source={{ provenance: { kind: "agent", agent: "capture" } }}
        onOpenHistory={() => {}}
      />,
    );
    const trigger = screen.getByRole("button", { name: /1998/ });
    const mark = trigger.parentElement;
    if (!mark) {
      throw new Error("the mark has no wrapper");
    }
    fireEvent.pointerEnter(mark);
    await waitFor(() => expect(screen.getByRole("region")).toBeTruthy());
    // A pointer that merely settled is not a reader asking to be moved: the
    // page must not grab focus off whatever they were doing.
    expect(document.activeElement).not.toBe(
      screen.getByText(englishCopy["evidence.fullHistory"]).closest("button"),
    );
    fireEvent.pointerLeave(mark);
    await waitFor(() => expect(screen.queryByRole("region")).toBeNull());
  });

  it("keeps one panel open at a time, whatever opened it", async () => {
    const user = userEvent.setup();
    show(
      <>
        <EvidenceMark
          value="1998"
          source={{ provenance: { kind: "agent", agent: "capture" } }}
        />
        <EvidenceMark
          value="Stuttgart"
          source={{ provenance: { kind: "agent", agent: "capture" } }}
        />
      </>,
    );

    // Keyboard only: pointer dismissal is not what should be enforcing this.
    await user.tab();
    await user.keyboard("{Enter}");
    expect(screen.getAllByRole("region")).toHaveLength(1);

    await user.tab();
    await user.keyboard("{Enter}");
    const open = screen.getAllByRole("region");
    expect(open).toHaveLength(1);
    expect(open[0].getAttribute("aria-label")).toContain("Stuttgart");
  });
});

// A claim is checked by resting on it: the receipt opens under a pointer that
// has settled on the value and closes once it has left, without a click.
it("opens under a settled pointer and closes when it leaves", async () => {
  armHoverIntent();
  show(
    <EvidenceMark
      value="1998"
      source={{
        provenance: { kind: "agent", agent: "capture" },
        snippet: "Founded in 1998",
      }}
    />,
  );
  const mark = screen.getByRole("button", { name: /1998/ }).parentElement;
  if (!mark) {
    throw new Error("the mark has no wrapper");
  }
  fireEvent.pointerEnter(mark);
  await waitFor(() => expect(screen.getByRole("region")).toBeTruthy());
  fireEvent.pointerLeave(mark);
  await waitFor(() => expect(screen.queryByRole("region")).toBeNull());
});

it("stays open for a reader who presses the value after resting on it", async () => {
  armHoverIntent();
  show(
    <EvidenceMark
      value="1998"
      source={{ provenance: { kind: "agent", agent: "capture" } }}
      onOpenHistory={() => {}}
    />,
  );
  const trigger = screen.getByRole("button", { name: /1998/ });
  const mark = trigger.parentElement;
  if (!mark) {
    throw new Error("the mark has no wrapper");
  }
  fireEvent.pointerEnter(mark);
  await waitFor(() => expect(screen.getByRole("region")).toBeTruthy());

  fireEvent.click(trigger);
  expect(screen.getByRole("region")).toBeTruthy();
  expect(document.activeElement).toBe(
    screen.getByRole("button", { name: englishCopy["evidence.fullHistory"] }),
  );

  fireEvent.click(trigger);
  await waitFor(() => expect(screen.queryByRole("region")).toBeNull());
});

// A mark beside its value shows a word ("bought", "read") rather than the value,
// and a voice user targets a control by the words on screen: the name has to
// open with that word (WCAG 2.5.3), then say which value it explains.
describe("evidence mark beside its value", () => {
  const source = {
    provenance: { kind: "connector" as const, connector: "Surfe" },
  };
  for (const [locale, word] of [
    ["en", "bought"],
    ["de", "gekauft"],
  ] as const) {
    it(`opens its name with the word it shows (${locale})`, () => {
      render(
        <LocaleProvider initial={locale}>
          <EvidenceMark value={word} subject="Head of Sales" source={source} />
        </LocaleProvider>,
      );
      const trigger = screen.getByRole("button");
      const name = trigger.getAttribute("aria-label") ?? "";
      expect(trigger.textContent).toBe(word);
      expect(name.startsWith(word)).toBe(true);
      expect(name).toContain("Head of Sales");
    });
  }
});
