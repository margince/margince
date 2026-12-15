/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { installFetchStub } from "../../testing/story-utils";
import { consentReason } from "./consentreason";
import { KnownPersonallyAction } from "./knownpersonally";

// The member's own "Known personally" mark. Setting asks for a reason and
// sends it. Removing asks first. Both only where the member may write.

type QualifyingEvent = components["schemas"]["ConsentQualifyingEvent"];
type GuardEntry = components["schemas"]["ContactConsentGuardEntry"];

const MARKED: QualifyingEvent = {
  kind: "known_personally",
  occurred_at: "2026-10-02T09:00:00Z",
  note: "Studied together",
};

const ROUTE = "/contacts/p-1/consent/known-personally";

function render(node: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{node}</LocaleProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("marking a contact as known personally", () => {
  it("refuses a blank reason, then sends the reason the member typed", async () => {
    const user = userEvent.setup();
    const marked = vi.fn(
      (body: unknown) =>
        new Response(
          JSON.stringify({
            id: "0193a5c0-0000-7000-8000-00000000e1e1",
            kind: "known_personally",
            occurred_at: "2026-10-02T09:00:00Z",
            note: (body as { note: string }).note,
            asks_for_quote: false,
            retracted: false,
          }),
          { status: 200, headers: { "content-type": "application/json" } },
        ),
    );
    installFetchStub({ [`PUT ${ROUTE}`]: marked });
    render(
      <KnownPersonallyAction contactId="p-1" event={undefined} mayWrite />,
    );

    await user.click(
      screen.getByRole("button", {
        name: englishCopy["consent.knownPersonally"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    const confirm = Array.from(dialog.querySelectorAll("button")).find(
      (button) => button.textContent === "Mark as known personally",
    );
    if (!confirm) throw new Error("the dialog has no confirm button");
    await user.click(confirm);
    expect(marked).not.toHaveBeenCalled();

    await user.type(screen.getByRole("textbox"), "  Studied together ");
    await user.click(confirm);
    await waitFor(() => expect(marked).toHaveBeenCalledTimes(1));
    expect(marked.mock.calls[0]?.[0]).toEqual({ note: "Studied together" });
  });

  it("asks before it removes the member's own mark", async () => {
    const user = userEvent.setup();
    const removed = vi.fn(() => new Response(null, { status: 204 }));
    installFetchStub({ [`DELETE ${ROUTE}`]: removed });
    render(<KnownPersonallyAction contactId="p-1" event={MARKED} mayWrite />);

    await user.click(screen.getByRole("button", { name: "Remove" }));
    expect(removed).not.toHaveBeenCalled();
    const dialog = await screen.findByRole("dialog");
    const confirm = Array.from(dialog.querySelectorAll("button")).find(
      (button) => button.textContent === "Remove",
    );
    if (!confirm) throw new Error("the dialog has no confirm button");
    await user.click(confirm);
    await waitFor(() => expect(removed).toHaveBeenCalledTimes(1));
  });

  it("offers nothing to a seat that may not write the contact", () => {
    render(
      <KnownPersonallyAction
        contactId="p-1"
        event={undefined}
        mayWrite={false}
      />,
    );
    expect(screen.queryByRole("button")).toBeNull();
  });
});

describe("the reason line of a known-personally answer", () => {
  it("says the member's own words", () => {
    const entry = {
      reason_code: "known_personally",
      reason: "you know them personally: Studied together",
      qualifying_event: MARKED,
    } as GuardEntry;
    const t = (
      key: keyof typeof englishCopy,
      values?: Record<string, string>,
    ) => englishCopy[key].replace("{note}", values?.note ?? "");
    expect(consentReason(entry, t as never, "en", browserZone())).toBe(
      "You know them personally: Studied together",
    );
  });
});
