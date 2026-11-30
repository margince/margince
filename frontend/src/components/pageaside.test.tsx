// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { InlineText } from "../design-system/inlinetext";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { PageAsideProvider, PageAsideToggle, usePageAside } from "./pageaside";
import { UnsavedGuard, useUnsavedGuard } from "./unsaved";

const KEY = "margince.pageAside.collapsed";

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.restoreAllMocks();
});

// A record screen's shape: it claims the pane, draws its content only while
// the pane is open, and carries the switch at the end of its tab row.
function Record() {
  const details = usePageAside();
  return (
    <>
      <PageAsideToggle />
      {details.open && <aside>Nine fields and the tags.</aside>}
    </>
  );
}

// A screen that offers no pane at all — it never claims one.
function Plain() {
  return <PageAsideToggle />;
}

function record(screen: ReactNode = <Record />) {
  const view = render(
    <LocaleProvider initial="en">
      <PageAsideProvider>{screen}</PageAsideProvider>
    </LocaleProvider>,
  );
  return {
    ...view,
    pane: () => view.container.querySelector("aside"),
  };
}

// The details pane is where a reader goes for the attributes, not what they
// open a record to see, so it starts folded until they say otherwise — and
// what they say is remembered.
describe("the details pane is open until folded", () => {
  it("starts open when nothing is remembered", () => {
    const { pane } = record();
    expect(pane()).not.toBeNull();
  });

  it("starts folded when the reader last folded it", () => {
    localStorage.setItem(KEY, "1");
    const { pane, getByRole } = record();
    expect(pane()).toBeNull();
    expect(
      getByRole("button", { name: englishCopy["record.panel.showDetails"] }),
    ).toBeInTheDocument();
  });

  it("remembers a fold and an unfold, and says which it offers", async () => {
    const user = userEvent.setup();
    const { pane, getByRole } = record();
    await user.click(
      getByRole("button", { name: englishCopy["record.panel.hideDetails"] }),
    );
    expect(pane()).toBeNull();
    expect(localStorage.getItem(KEY)).toBe("1");
    await user.click(
      getByRole("button", { name: englishCopy["record.panel.showDetails"] }),
    );
    expect(pane()).not.toBeNull();
    expect(
      getByRole("button", { name: englishCopy["record.panel.hideDetails"] }),
    ).toHaveAttribute("aria-pressed", "true");
    expect(localStorage.getItem(KEY)).toBe("0");
  });

  it("starts open when storage refuses to answer", () => {
    const refused = vi
      .spyOn(Storage.prototype, "getItem")
      .mockImplementation(() => {
        throw new Error("storage refused");
      });
    // Restored here: the afterEach restoreAllMocks left this prototype spy in
    // place, and the next case then read a refusing storage.
    try {
      const { pane } = record();
      expect(pane()).not.toBeNull();
    } finally {
      refused.mockRestore();
    }
  });
});

// A switch for a pane that does not exist is a control that does nothing: a
// screen whose composer holds the pane's place offers neither.
describe("the switch goes with the pane", () => {
  it("is absent on a screen that claims no pane", () => {
    localStorage.setItem(KEY, "0");
    const { pane, queryByRole } = record(<Plain />);
    expect(pane()).toBeNull();
    expect(queryByRole("button")).toBeNull();
  });

  it("starts open on a surface with no reader to remember", () => {
    const view = render(
      <LocaleProvider initial="en">
        <PageAsideProvider open>
          <Record />
        </PageAsideProvider>
      </LocaleProvider>,
    );
    expect(view.container.querySelector("aside")).not.toBeNull();
  });
});

describe("a controlled switch", () => {
  it("is pressed once toggled and takes the caller's hide label", async () => {
    function Queue() {
      const [open, setOpen] = useState(false);
      return (
        <LocaleProvider initial="en">
          <PageAsideProvider>
            <PageAsideToggle
              controlled={{
                open,
                labels: {
                  show: englishCopy["brief.queue.show"],
                  hide: "Hide Worklist",
                },
                onToggle: () => setOpen(!open),
              }}
            />
          </PageAsideProvider>
        </LocaleProvider>
      );
    }
    render(<Queue />);
    const toggle = screen.getByRole("button", {
      name: englishCopy["brief.queue.show"],
    });
    await userEvent.click(toggle);
    expect(toggle).toHaveAttribute("aria-pressed", "true");
    expect(toggle).toHaveAccessibleName("Hide Worklist");
  });
});

function ProtectedDetails() {
  const details = usePageAside();
  const [dirty, setDirty] = useState(false);
  useUnsavedGuard(dirty, "details");
  return (
    <>
      <PageAsideToggle />
      {details.open && (
        <InlineText
          label="Name"
          placeholder="Not set"
          value="Original"
          canEdit
          onDirtyChange={setDirty}
          onSave={async () => undefined}
        />
      )}
    </>
  );
}

describe("the switch while a field holds an unsaved edit", () => {
  it("refuses to fold until the edit is discarded", async () => {
    const user = userEvent.setup();
    render(
      <LocaleProvider initial="en">
        <UnsavedGuard address="record" onKeep={() => undefined}>
          {() => (
            <PageAsideProvider open>
              <ProtectedDetails />
            </PageAsideProvider>
          )}
        </UnsavedGuard>
      </LocaleProvider>,
    );
    const hide = () =>
      screen.getByRole("button", {
        name: englishCopy["record.panel.hideDetails"],
      });
    await user.click(
      await screen.findByRole("button", { name: /^Change Name/ }),
    );
    expect(hide()).toBeEnabled();
    await user.type(
      await screen.findByRole("textbox", { name: "Name" }),
      " revised",
    );
    expect(hide()).toBeDisabled();
    await user.keyboard("{Escape}");
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["unsaved.discard"],
      }),
    );
    await waitFor(() => expect(hide()).toBeEnabled());
  });
});
