/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RestrictedRecordsCard } from "../../features/settings/restrictedrecords";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { RequestsPanel } from "./settings.privacy";

// The Held lane shows what a statutory obligation holds, by transaction and
// deadline, never the correspondence. A role without the authority sees why not.

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const HELD_ANGEBOT = {
  activity_id: "00000000-0000-4000-8000-0000000000b1",
  kind: "email",
  occurred_at: "2025-03-04T09:00:00Z",
  restricted_at: "2026-08-18T07:00:00Z",
  restricted_until: "2032-01-01T00:00:00Z",
  reason: "commercial_correspondence · §257 HGB / §147 AO",
  deals: [
    { id: "00000000-0000-4000-8000-0000000000d1", name: "Acme rollout" },
    { id: "00000000-0000-4000-8000-0000000000d2", name: "Acme renewal" },
  ],
  redacted_fields: ["raw", "counterparty_email"],
};

// A record a project qualifies on its own (handelsbriefArm needs no deal for
// a project) — the ordinary shape for correspondence from a negotiation that
// was lost, or from delivery work years after the deal that started it.
const HELD_BY_PROJECT_ONLY = {
  activity_id: "00000000-0000-4000-8000-0000000000b2",
  kind: "email",
  occurred_at: "2025-03-04T09:00:00Z",
  restricted_at: "2026-08-18T07:00:00Z",
  restricted_until: "2032-01-01T00:00:00Z",
  reason: "commercial_correspondence · §257 HGB / §147 AO",
  deals: [],
  projects: [
    {
      id: "00000000-0000-4000-8000-0000000000p1",
      name: "Halloran Seilerei rope refit",
    },
  ],
  redacted_fields: [],
};

type Sent = { key: string; body: unknown };

function backend(
  allow: GrantSpec,
  records: unknown[],
  overrides: Record<string, () => Response> = {},
): Sent[] {
  const sent: Sent[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request =
        input instanceof Request ? input : new Request(String(input), init);
      const url = new URL(request.url, "https://test.local");
      const key = `${request.method} ${url.pathname.replace(/^\/v1/, "")}`;
      let body: unknown = null;
      if (request.method !== "GET") {
        body = await request.json().catch(() => null);
      }
      sent.push({ key, body });
      const override = overrides[key];
      if (override) {
        return override();
      }
      if (key === "GET /me") {
        return jsonResponse(meFixture({ allow }));
      }
      if (key === "GET /confirm-submissions") {
        return jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        });
      }
      if (key === "GET /retention/restrictions") {
        return jsonResponse({
          data: records,
          page: { next_cursor: null, has_more: false },
        });
      }
      if (
        request.method === "POST" &&
        key.startsWith("POST /retention/restrictions")
      ) {
        return new Response(null, { status: 204 });
      }
      throw new Error(`unexpected request: ${key}`);
    }),
  );
  return sent;
}

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

// The lane as the page shows it, verbs in the panel head: Requests, on Held.
async function renderHeld() {
  const user = userEvent.setup();
  render(<RequestsPanel />);
  await user.click(await screen.findByRole("button", { name: /^Held/ }));
  return user;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("RestrictedRecordsCard", () => {
  it("lists what is held, by every qualifying deal, and never the correspondence", async () => {
    backend({ retention_policy: ["read"] }, [HELD_ANGEBOT]);
    render(<RestrictedRecordsCard />);

    expect(await screen.findByText("Acme rollout, Acme renewal")).toBeVisible();
    expect(
      screen.getByText(
        englishCopy["restricted.class.commercialCorrespondence"],
      ),
    ).toBeVisible();
    expect(screen.getByText("§257 HGB / §147 AO")).toBeVisible();
    expect(screen.getByText("2 fields removed")).toBeVisible();
    // The wire carries no subject or body, and the card asks for none — but
    // the assertion is about the screen: nothing that reads like the message.
    expect(screen.queryByText(/Angebot/)).not.toBeInTheDocument();
  });

  // The count decided a wording, in a single key with the number poured into
  // it, so one removed field read "1 fields removed". Only zero was guarded.
  it("says one removed field in the singular", async () => {
    backend({ retention_policy: ["read"] }, [
      { ...HELD_ANGEBOT, redacted_fields: ["raw"] },
    ]);
    render(<RestrictedRecordsCard />);

    expect(await screen.findByText("1 field removed")).toBeVisible();
  });

  // A project link qualifies correspondence on its own — the screen used to
  // check only `deals` and print "No deal on record" over a project name the
  // server had already sent it.
  it("names the qualifying project when no deal holds the record", async () => {
    backend({ retention_policy: ["read"] }, [HELD_BY_PROJECT_ONLY]);
    render(<RestrictedRecordsCard />);

    expect(
      await screen.findByText("Halloran Seilerei rope refit"),
    ).toBeVisible();
    expect(
      screen.queryByText(englishCopy["restricted.noDeal"]),
    ).not.toBeInTheDocument();
  });

  it("says when nothing is held", async () => {
    backend({ retention_policy: ["read"] }, []);
    render(<RestrictedRecordsCard />);
    expect(
      await screen.findByText(englishCopy["restricted.empty"]),
    ).toBeVisible();
  });

  it("releases a held record only with a stated reason, and says the release erases", async () => {
    const sent = backend({ retention_policy: ["read", "update"] }, [
      HELD_ANGEBOT,
    ]);
    const user = userEvent.setup();
    render(<RestrictedRecordsCard />);

    await user.click(
      await screen.findByRole("button", { name: /^Release email of/i }),
    );
    // The reason is what makes it a decision rather than a toggle, so the
    // confirm asks for one before anything is sent.
    const confirm = screen.getByRole("button", {
      name: englishCopy["restricted.release.confirm"],
    });
    expect(screen.getByText(/Releasing ERASES the record/)).toBeVisible();
    await user.click(confirm);
    const why = screen.getByRole("textbox", { name: /Why/ });
    expect(screen.getByText("Why is required.")).toBeVisible();
    expect(why).toHaveFocus();
    expect(sent.some((call) => call.key.endsWith("/release"))).toBe(false);

    await user.type(why, "wrongly classified: marketing inquiry");
    await user.click(confirm);

    await waitFor(() =>
      expect(sent.find((call) => call.key.endsWith("/release"))?.body).toEqual({
        reason: "wrongly classified: marketing inquiry",
      }),
    );
  });

  it("keeps the release dialog open over the server's refusal", async () => {
    backend({ retention_policy: ["read", "update"] }, [HELD_ANGEBOT], {
      [`POST /retention/restrictions/${HELD_ANGEBOT.activity_id}/release`]:
        () =>
          jsonResponse(
            {
              title: "Forbidden",
              status: 403,
              code: "permission_denied",
              detail: "no",
            },
            403,
          ),
    });
    const user = userEvent.setup();
    render(<RestrictedRecordsCard />);

    await user.click(
      await screen.findByRole("button", { name: /^Release email of/i }),
    );
    const dialog = screen.getByRole("dialog");
    await user.type(within(dialog).getByRole("textbox", { name: /Why/ }), "x");
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["restricted.release.confirm"],
      }),
    );

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      /do not have permission/i,
    );
  });

  it("says since when a record has been held, under the date it is held to", async () => {
    backend({ retention_policy: ["read"] }, [HELD_ANGEBOT]);
    render(<RestrictedRecordsCard />);

    const row = (await screen.findByText("Acme rollout, Acme renewal")).closest(
      "tr",
    );
    expect(row).not.toBeNull();
    if (row) {
      expect(within(row).getByText(/^Since /)).toBeVisible();
      expect(within(row).getByText("Email")).toBeVisible();
    }
  });

  it("says a failed read failed, with a retry, rather than that nothing is held", async () => {
    backend({ retention_policy: ["read"] }, [], {
      "GET /retention/restrictions": () =>
        jsonResponse(
          {
            title: "Internal Server Error",
            status: 500,
            code: "internal",
            detail: "the restriction list is unreachable",
          },
          500,
        ),
    });
    render(<RestrictedRecordsCard />);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      /restriction list is unreachable/,
    );
    expect(screen.getByRole("button", { name: /retry/i })).toBeVisible();
    expect(
      screen.queryByText(englishCopy["restricted.empty"]),
    ).not.toBeInTheDocument();
  });

  it("pins a record by its id, and keeps the confirm shut on a malformed one", async () => {
    const sent = backend({ retention_policy: ["read", "update"] }, []);
    const user = await renderHeld();

    await user.click(
      screen.getByRole("button", {
        name: englishCopy["restricted.pin.action"],
      }),
    );
    const dialog = screen.getByRole("dialog");
    const confirm = within(dialog).getByRole("button", {
      name: englishCopy["restricted.pin.confirm"],
    });
    await user.type(
      within(dialog).getByRole("textbox", { name: /Why/ }),
      "missed by the derivation",
    );
    const id = within(dialog).getByRole("textbox", { name: /Record ID/ });
    await user.type(id, "not-a-record");
    expect(id).toHaveAccessibleDescription(/Not a valid record ID/);
    await user.click(confirm);
    expect(id).toHaveFocus();
    expect(sent.some((call) => call.key.endsWith("/pin"))).toBe(false);

    await user.clear(id);
    await user.type(id, HELD_ANGEBOT.activity_id);
    await user.click(confirm);
    await waitFor(() =>
      expect(sent.find((call) => call.key.endsWith("/pin"))).toEqual({
        key: `POST /retention/restrictions/${HELD_ANGEBOT.activity_id}/pin`,
        body: { reason: "missed by the derivation" },
      }),
    );
  });

  it("counts what is held on the lane's switch", async () => {
    backend({ retention_policy: ["read"] }, [HELD_ANGEBOT]);
    render(<RequestsPanel />);
    expect(
      await screen.findByRole("button", { name: /^Held\W+1$/ }),
    ).toBeVisible();
  });

  it("claims no count while more held records wait on a next page", async () => {
    backend({ retention_policy: ["read"] }, [], {
      "GET /retention/restrictions": () =>
        jsonResponse({
          data: [HELD_ANGEBOT],
          page: { next_cursor: "next", has_more: true },
        }),
    });
    await renderHeld();
    // The read has landed: its row is on screen, and still no count is claimed.
    expect(await screen.findByText("Acme rollout, Acme renewal")).toBeVisible();
    expect(screen.getByRole("button", { name: /^Held$/ })).toBeVisible();
  });

  it("releases a row whatever shape its id has, since the server named it", async () => {
    backend({ retention_policy: ["read", "update"] }, [
      { ...HELD_ANGEBOT, activity_id: "held-1" },
    ]);
    const user = userEvent.setup();
    render(<RestrictedRecordsCard />);

    await user.click(
      await screen.findByRole("button", { name: /^Release email of/i }),
    );
    await user.type(screen.getByRole("textbox", { name: /Why/ }), "erase it");
    expect(
      screen.getByRole("button", {
        name: englishCopy["restricted.release.confirm"],
      }),
    ).toBeEnabled();
  });

  it("offers no pin to a role that may decide but not read what is held", async () => {
    backend({ retention_policy: ["update"] }, []);
    await renderHeld();
    expect(await screen.findByText(/Only an administrator/)).toBeVisible();
    expect(
      screen.queryByRole("button", {
        name: englishCopy["restricted.pin.action"],
      }),
    ).not.toBeInTheDocument();
  });

  it("offers no decision to a role that may read the list but not decide", async () => {
    backend({ retention_policy: ["read"] }, [HELD_ANGEBOT]);
    await renderHeld();
    expect(await screen.findByText("Acme rollout, Acme renewal")).toBeVisible();
    expect(
      screen.queryByRole("button", { name: /^Release/ }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", {
        name: englishCopy["restricted.pin.action"],
      }),
    ).not.toBeInTheDocument();
  });

  it("is withheld, not absent, without the retention authority", async () => {
    backend({}, [HELD_ANGEBOT]);
    render(<RestrictedRecordsCard />);
    expect(
      await screen.findByText(
        /Only an administrator or operations user can see which records/,
      ),
    ).toBeVisible();
    expect(
      screen.queryByText("Acme rollout, Acme renewal"),
    ).not.toBeInTheDocument();
  });
});
