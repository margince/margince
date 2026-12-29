/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubClipboard } from "../../design-system/clipboard-testing";
import { takesPress } from "../../design-system/pressable";
import { UTC_ZONE } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { busyUsage } from "../../testing/agentallowances.fixtures";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import { SettingsScreen, settingsAddress } from "./settings";

// The screen reads the browser's zone here, so the suite names it.
beforeEach(() => pretendReaderZone(UTC_ZONE));

// Minting a passport, in its own file rather than as more of `settings.test.tsx`
// — that one is already well past the 1000-line ceiling the frontend guide sets,
// and a suite stops being navigable long before it stops running.
//
// The flow issues a credential and discloses it EXACTLY ONCE, and it had no
// test at all while it was a row of controls inside the card. What is held here
// is what the mint dialog owes a reader: a named group of choices, a refusal it
// cannot submit past, the token surfaced where it cannot be missed, and a
// dialog that never takes that token away by closing.

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  Reflect.deleteProperty(URL, "createObjectURL");
  Reflect.deleteProperty(URL, "revokeObjectURL");
  globalThis.localStorage.clear();
  globalThis.location.hash = "";
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const render = (tab: string) => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <SettingsScreen route={settingsAddress(tab)} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
};

// The POST answers with a token exactly once, and the caller decides whether it
// succeeds or hangs, so a refusal and an in-flight attempt are both reachable
// without a second fixture.
const API_BASE = "https://crm.example.test/v1";

function mintBackend(
  opts: {
    refuse?: boolean;
    hang?: boolean;
    expired?: boolean;
    bundle?: "serves" | "refuses";
    listHangs?: boolean;
  } = {},
): ReturnType<typeof vi.fn> {
  return vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input instanceof Request ? input.url : input);
    const method = input instanceof Request ? input.method : "GET";
    if (url.endsWith("/v1/me")) {
      return jsonResponse({
        user: { email: "ada@acme.test" },
        roles: ["admin"],
        teams: [],
      });
    }
    if (url.includes("/passports") && method === "POST") {
      // Never settles, so the pending branch is a real state rather than a
      // window a test has to race.
      if (opts.hang) return new Promise<Response>(() => {});
      if (opts.expired) {
        return jsonResponse(
          {
            type: "about:blank",
            title: "Unauthorized",
            status: 401,
            detail: "Your session has expired.",
          },
          401,
        );
      }
      if (opts.refuse) {
        return jsonResponse(
          {
            type: "about:blank",
            title: "Forbidden",
            status: 403,
            detail: "Your seat cannot lend that scope.",
          },
          403,
        );
      }
      return jsonResponse({
        id: "pp-new",
        label: "Scout",
        scopes: ["read", "draft"],
        created_at: "2026-08-01T08:00:00Z",
        expires_at: null,
        revoked_at: null,
        token: "mgp_live_0f3a91c4",
      });
    }
    if (url.endsWith("/v1/agent-bundle")) {
      if (opts.bundle === "refuses") {
        return jsonResponse(
          {
            type: "about:blank",
            title: "Service Unavailable",
            status: 503,
            detail: "Set MARGINCE_PUBLIC_BASE_URL to serve the skill.",
          },
          503,
        );
      }
      return new Response(new Blob(["PK"]), {
        status: 200,
        headers: {
          "Content-Type": "application/zip",
          "Content-Disposition": 'attachment; filename="margince-skill.zip"',
        },
      });
    }
    if (opts.listHangs) return new Promise<Response>(() => {});
    return jsonResponse({
      data: [],
      api_base_url: API_BASE,
      page: { next_cursor: null, has_more: false },
    });
  });
}

// One instance per test, never per interaction: a second instance silently
// forgets which keys and buttons the first left held.
//
// The CARD's verb — in its header band, beside the title, since minting is what
// the card is for rather than one of the credentials it lists — names the THING
// it creates ("New passport") while the dialog's submit names the act ("Mint
// passport"), so the two are never one name for two acts. That is what lets
// every assertion below name the button it means.
async function openUnnamedMintDialog(user: ReturnType<typeof userEvent.setup>) {
  render("agents");
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["settings.mintOpen"],
    }),
  );
  return screen.findByRole("dialog");
}

// Create passport waits for a name, so most dialogs here start with one typed.
async function openMintDialog(user: ReturnType<typeof userEvent.setup>) {
  const dialog = await openUnnamedMintDialog(user);
  await user.type(within(dialog).getByLabelText(/^Agent name/), "Scout");
  return dialog;
}

describe("PassportCard — minting", () => {
  it("keeps Create passport closed until the agent has a name, and caps the name", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", mintBackend());
    const dialog = await openUnnamedMintDialog(user);
    const submit = within(dialog).getByRole("button", {
      name: englishCopy["settings.mint"],
    });
    expect(submit).toHaveAttribute("aria-disabled", "true");
    expect(
      document.getElementById(submit.getAttribute("aria-describedby") ?? "")
        ?.textContent,
    ).toBe(englishCopy["settings.passportNameRequired"]);

    const name = within(dialog).getByLabelText(/^Agent name/);
    await user.type(name, "   ");
    expect(submit).toHaveAttribute("aria-disabled", "true");
    await user.type(name, "Scout");
    expect(takesPress(submit)).toBe(true);
  });

  // The server trims and counts code points: 120 emoji with spaces around
  // them fit, 121 do not.
  it("counts the trimmed name in code points against the 120 limit", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", mintBackend());
    const dialog = await openUnnamedMintDialog(user);
    const submit = within(dialog).getByRole("button", {
      name: englishCopy["settings.mint"],
    });
    const name = within(dialog).getByLabelText(/^Agent name/);
    fireEvent.change(name, { target: { value: `  ${"😀".repeat(120)}  ` } });
    expect(takesPress(submit)).toBe(true);

    fireEvent.change(name, { target: { value: `  ${"😀".repeat(121)}  ` } });
    expect(submit).toHaveAttribute("aria-disabled", "true");
    expect(
      within(dialog).getAllByText(englishCopy["settings.passportNameTooLong"]),
    ).toBeTruthy();
    expect(
      document.getElementById(submit.getAttribute("aria-describedby") ?? "")
        ?.textContent,
    ).toBe(englishCopy["settings.passportNameTooLong"]);
  });

  it("puts the form in a form-width dialog, with the scopes as a named group", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", mintBackend());
    const dialog = await openUnnamedMintDialog(user);
    // The passport and the code example each need a line of their own.
    expect(dialog).toHaveClass("modal-form");

    // The name field is a real label, not a span pointed at by
    // aria-labelledby: clicking the words has to focus the control.
    const name = within(dialog).getByLabelText(/^Agent name/);
    await user.click(within(dialog).getByText("Agent name"));
    expect(name).toHaveFocus();

    // Five choices that belong together ARE a group, and the group has a name.
    const group = within(dialog).getByRole("group", {
      name: /agent permissions/i,
    });
    expect(within(group).getAllByRole("checkbox")).toHaveLength(5);
  });

  it("refuses a passport with no scope, and says why", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", mintBackend());
    const dialog = await openMintDialog(user);
    const group = within(dialog).getByRole("group", {
      name: /agent permissions/i,
    });

    // read and draft are on by default; clearing both leaves a credential that
    // could do nothing.
    for (const box of within(group).getAllByRole("checkbox")) {
      if ((box as HTMLInputElement).checked) await user.click(box);
    }

    const submit = within(dialog).getByRole("button", {
      name: englishCopy["settings.mint"],
    });
    expect(submit).toHaveAttribute("aria-disabled", "true");
    // Refused, and the reason is attached to the control rather than left in a
    // title no screen reader announces on a disabled button.
    const describedBy = submit.getAttribute("aria-describedby");
    expect(describedBy).toBeTruthy();
    expect(document.getElementById(describedBy ?? "")?.textContent).toMatch(
      /select at least one permission/i,
    );
  });

  it("shows the token once, moves focus to it, and does not close itself", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", mintBackend());
    const dialog = await openMintDialog(user);
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["settings.mint"],
      }),
    );

    const token = await within(dialog).findByText("mgp_live_0f3a91c4");
    // Focus lands on the region holding it. The token is shown once, and a
    // reader left on the button would have to hunt for it.
    const region = token.closest(".passport-token");
    expect(region).toBeTruthy();
    expect(region).toHaveFocus();
    // Still open. Closing on success would take the only sight of the
    // credential with it.
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("announces a refused mint beside the button that produced it", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", mintBackend({ refuse: true }));
    const dialog = await openMintDialog(user);
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["settings.mint"],
      }),
    );

    const alert = await within(dialog).findByRole("alert");
    expect(alert).toHaveTextContent(/cannot lend that scope/i);
    // In the form, not in a band elsewhere on the card.
    expect(alert.closest("form")).toBeTruthy();
  });

  // An expired session is not a mint that quietly did nothing.
  //
  // The `me` probe is cached for five minutes, so a 401 here used to leave the
  // screen believing it was signed in: the button failed in silence and the
  // human had no way to learn why. That silence is what made the OAuth consent
  // screen's empty-passport guide inescapable — it sends you here to mint, the
  // mint 401s without saying so, and going back finds no passport and renders
  // the same guide again.
  //
  // Held here: the probe is re-run (so AuthGate re-evaluates and puts up the
  // login screen), every other cached answer is dropped (so the next contact to
  // sign in this tab is not shown this one's passport list), and the refusal is
  // still reported. The boundary's own rendering is AuthGate's contract and is
  // covered where AuthGate is.
  it("re-probes the session and drops other caches when the mint is unauthorized", async () => {
    const user = userEvent.setup();
    const backend = mintBackend({ expired: true });
    vi.stubGlobal("fetch", backend);

    const client = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    });
    rtlRender(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <SettingsScreen route={settingsAddress("agents")} />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    // The ROW's verb opens the dialog; the dialog's submit is the plain label
    // clicked further down. This case renders its own client rather than going
    // through `openMintDialog`, because it reads the cache the mint is supposed to
    // drop.
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["settings.mintOpen"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText(/^Agent name/), "Scout");

    // A cache entry from this session, which the next one must not inherit.
    client.setQueryData(["some-other-screen"], { secret: "previous session" });
    const meCallsBefore = backend.mock.calls.filter((call) =>
      String(call[0] instanceof Request ? call[0].url : call[0]).endsWith(
        "/v1/me",
      ),
    ).length;

    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["settings.mint"],
      }),
    );

    // The refusal is still shown where every other mint failure is shown.
    const alert = await within(dialog).findByRole("alert");
    expect(alert).toHaveTextContent(/session has expired/i);

    // The probe was re-run rather than left on its cached answer.
    await vi.waitFor(() => {
      const meCallsAfter = backend.mock.calls.filter((call) =>
        String(call[0] instanceof Request ? call[0].url : call[0]).endsWith(
          "/v1/me",
        ),
      ).length;
      expect(meCallsAfter).toBeGreaterThan(meCallsBefore);
    });

    // And nothing of this session is left for the next one to render.
    expect(client.getQueryData(["some-other-screen"])).toBeUndefined();
  });

  // The one that is about losing a credential rather than about layout.
  // `mint.reset()` detaches the observer; it does not cancel the request. A mint
  // closed mid-flight therefore still creates a passport on the server, and its
  // token — disclosed once, never re-served — goes with the closed dialog. So
  // the dialog refuses to close while the request is outstanding.
  it("cannot be closed while the mint is in flight", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", mintBackend({ hang: true }));
    const dialog = await openMintDialog(user);
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["settings.mint"],
      }),
    );

    const cancel = await within(dialog).findByRole("button", {
      name: "Cancel",
    });
    expect(cancel).toBeDisabled();
    expect(
      within(dialog).getByRole("button", { name: "Close" }),
    ).toBeDisabled();
    await user.keyboard("{Escape}");
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("keeps the token on screen through Escape, the backdrop and the X; Done is the way out", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", mintBackend());
    const dialog = await openMintDialog(user);
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["settings.mint"],
      }),
    );
    await within(dialog).findByText("mgp_live_0f3a91c4");

    await user.keyboard("{Escape}");
    const overlay = dialog.closest(".overlay");
    if (overlay instanceof HTMLElement) {
      await user.click(overlay);
    }
    expect(
      within(dialog).getByRole("button", { name: "Close" }),
    ).toBeDisabled();
    expect(screen.getByText("mgp_live_0f3a91c4")).toBeTruthy();

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("starts clean on re-open rather than showing the last mint's token", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", mintBackend());
    const dialog = await openMintDialog(user);
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["settings.mint"],
      }),
    );
    await within(dialog).findByText("mgp_live_0f3a91c4");
    await user.click(within(dialog).getByRole("button", { name: "Done" }));

    await screen.findByRole("button", {
      name: englishCopy["settings.mintOpen"],
    });
    expect(screen.queryByRole("dialog")).toBeNull();
    await user.click(
      screen.getByRole("button", { name: englishCopy["settings.mintOpen"] }),
    );
    const reopened = await screen.findByRole("dialog");
    expect(reopened).toBeTruthy();
    expect(within(reopened).queryByText("mgp_live_0f3a91c4")).toBeNull();
    expect(within(reopened).getByLabelText(/^Agent name/)).toHaveValue("");
  });
});

// What the anchor was told to save, read at the click: the module removes it
// straight after.
function captureDownloads(): string[] {
  const saved: string[] = [];
  Object.defineProperties(URL, {
    createObjectURL: { configurable: true, value: vi.fn(() => "blob:skill") },
    revokeObjectURL: { configurable: true, value: vi.fn() },
  });
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    saved.push(this.download);
  });
  return saved;
}

function bundleRequests(backend: ReturnType<typeof vi.fn>): number {
  return backend.mock.calls.filter((call) =>
    String(call[0] instanceof Request ? call[0].url : call[0]).endsWith(
      "/v1/agent-bundle",
    ),
  ).length;
}

async function snippetOf(scope: HTMLElement) {
  return within(scope).findByTestId("passport-snippet");
}

describe("PassportCard — using a passport", () => {
  it("says what a passport is and offers both ways to use one", async () => {
    vi.stubGlobal("fetch", mintBackend());
    render("agents");
    expect(
      await screen.findByText(englishCopy["settings.passportsSub"]),
    ).toBeTruthy();
    expect(
      screen.getByText(englishCopy["settings.passportUseAi"]),
    ).toBeTruthy();
    expect(
      await screen.findByText(englishCopy["settings.passportUseCode"]),
    ).toBeTruthy();
    expect(
      screen.getByRole("heading", {
        name: englishCopy["settings.passportsYours"],
      }),
    ).toBeTruthy();
    expect(screen.getByText(/listed under Your connections/)).toBeTruthy();
  });

  it("shows no code row until the server states the API address", async () => {
    vi.stubGlobal("fetch", mintBackend({ listHangs: true }));
    render("agents");
    expect(
      await screen.findByText(englishCopy["settings.passportUseAi"]),
    ).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["settings.passportUseCode"]),
    ).toBeNull();
  });

  it("downloads the skill as margince-skill.zip with no passport minted", async () => {
    const user = userEvent.setup();
    const backend = mintBackend();
    vi.stubGlobal("fetch", backend);
    const saved = captureDownloads();
    render("agents");
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["settings.skillDownload"],
      }),
    );
    await vi.waitFor(() => expect(saved).toEqual(["margince-skill.zip"]));
    expect(bundleRequests(backend)).toBe(1);
  });

  it("says why the skill did not download", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", mintBackend({ bundle: "refuses" }));
    const saved = captureDownloads();
    render("agents");
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["settings.skillDownload"],
      }),
    );
    const cause = await screen.findByText(/MARGINCE_PUBLIC_BASE_URL/);
    expect(cause.closest('[role="alert"]')).toHaveTextContent(
      englishCopy["settings.skillDownloadFailed"],
    );
    expect(saved).toEqual([]);
  });

  it("switches the example's language and copies the code it shows", async () => {
    const user = userEvent.setup();
    const clipboard = stubClipboard("accepts");
    vi.stubGlobal("fetch", mintBackend());
    render("agents");
    const snippet = await snippetOf(document.body);
    expect(snippet).toHaveTextContent(`curl "${API_BASE}/companies?limit=5"`);

    await user.click(screen.getByRole("button", { name: "Python" }));
    expect(snippet).toHaveTextContent('os.environ["MARGINCE_PASSPORT"]');
    await user.click(screen.getByRole("button", { name: "JavaScript" }));
    expect(snippet).toHaveTextContent("process.env.MARGINCE_PASSPORT");
    expect(snippet).toHaveTextContent(`${API_BASE}/companies?limit=5`);

    await user.click(
      screen.getByRole("button", { name: englishCopy["settings.snippetCopy"] }),
    );
    await vi.waitFor(() => expect(clipboard.written).toHaveLength(1));
    expect(clipboard.written[0]).toBe(snippet.textContent);
    expect(clipboard.written[0]).toContain("fetch(");
  });

  it("copies the new passport, keeps it out of the live region and out of the example", async () => {
    const user = userEvent.setup();
    const clipboard = stubClipboard("accepts");
    vi.stubGlobal("fetch", mintBackend());
    const dialog = await openMintDialog(user);
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["settings.mint"],
      }),
    );
    await within(dialog).findByText("mgp_live_0f3a91c4");

    const status = within(dialog).getByRole("status");
    expect(status).toHaveTextContent(/passport created/i);
    expect(status.textContent).not.toContain("mgp_");

    const snippet = await snippetOf(dialog);
    expect(snippet.textContent).toContain("$MARGINCE_PASSPORT");
    expect(snippet.textContent).not.toContain("mgp_");

    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["settings.tokenCopy"],
      }),
    );
    await vi.waitFor(() =>
      expect(clipboard.written).toEqual(["mgp_live_0f3a91c4"]),
    );
  });

  it("downloads the skill from the dialog without closing it", async () => {
    const user = userEvent.setup();
    const backend = mintBackend();
    vi.stubGlobal("fetch", backend);
    const saved = captureDownloads();
    const dialog = await openMintDialog(user);
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["settings.mint"],
      }),
    );
    await within(dialog).findByText("mgp_live_0f3a91c4");
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["settings.skillDownload"],
      }),
    );
    await vi.waitFor(() => expect(saved).toEqual(["margince-skill.zip"]));
    expect(within(dialog).getByText("mgp_live_0f3a91c4")).toBeTruthy();
  });
});

function listBackend(passports: readonly Record<string, unknown>[]) {
  return vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input instanceof Request ? input.url : input);
    if (url.endsWith("/v1/me")) {
      return jsonResponse({
        user: { email: "ada@acme.test" },
        roles: ["admin"],
        teams: [],
      });
    }
    if (url.includes("/passports")) {
      return jsonResponse({
        data: passports,
        api_base_url: API_BASE,
        page: { next_cursor: null, has_more: false },
      });
    }
    return jsonResponse({
      data: [],
      page: { next_cursor: null, has_more: false },
    });
  });
}

const USED = {
  id: "pp-used",
  label: "Scout",
  scopes: ["read", "send"],
  created_at: "2026-07-01T08:00:00Z",
  last_used_at: "2026-09-28T14:10:00Z",
  expires_at: "2026-10-31T08:00:00Z",
  revoked_at: null,
};

const UNUSED = {
  id: "pp-unused",
  label: "Night runner",
  scopes: ["read"],
  created_at: "2026-07-01T08:00:00Z",
  last_used_at: null,
  expires_at: null,
  revoked_at: null,
};

function cellOf(row: HTMLElement, column: string): HTMLElement {
  const headers = within(row.closest("table") as HTMLElement).getAllByRole(
    "columnheader",
  );
  const at = headers.findIndex((header) => header.textContent === column);
  return within(row).getAllByRole("cell")[at];
}

describe("PassportCard: the list", () => {
  it("names a passport minted without a name, in its row, its buttons and the Revoke dialog", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", listBackend([{ ...UNUSED, label: "  " }]));
    render("agents");
    const row = (
      await screen.findByText(englishCopy["settings.passportUnnamed"])
    ).closest("tr");
    if (!row) throw new Error("the passport row is not rendered");

    await user.click(
      within(row).getByRole("button", {
        name: "Actions for Unnamed passport",
      }),
    );
    await user.click(
      await screen.findByRole("button", { name: "Revoke Unnamed passport" }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText(englishCopy["settings.passportUnnamed"]),
    ).toBeTruthy();
  });

  it("shows when each passport was last used, and says Never for one no agent has used", async () => {
    vi.stubGlobal("fetch", listBackend([USED, UNUSED]));
    render("agents");
    const used = (await screen.findByText("Scout")).closest("tr");
    const unused = screen.getByText("Night runner").closest("tr");
    if (!(used && unused)) {
      throw new Error("the passport rows are not rendered");
    }
    expect(cellOf(used, "Last used")).toHaveTextContent("28/09/2026");
    expect(cellOf(unused, "Last used")).toHaveTextContent("Never");
    expect(cellOf(used, "Expires")).toHaveTextContent("31/10/2026");
    expect(cellOf(unused, "Expires")).toHaveTextContent("No expiry");
    expect(cellOf(used, "Permissions")).toHaveTextContent(
      "Read recordsSend messages",
    );
    expect(screen.queryByText("Credential")).toBeNull();
  });

  // The fold is a container query no DOM test paints. Held here: the dates
  // leave sight but stay read, and their caption under the name is not read.
  it("folds the dates under the name, read once by their own headings", async () => {
    vi.stubGlobal("fetch", listBackend([USED]));
    render("agents");
    const row = (await screen.findByText("Scout")).closest("tr");
    if (!row) {
      throw new Error("the passport row is not rendered");
    }
    expect(cellOf(row, "Name")).toHaveAttribute("data-fold", "title");
    expect(cellOf(row, "Last used")).toHaveAttribute("data-fold", "hide");
    expect(cellOf(row, "Expires")).toHaveAttribute("data-fold", "hide");
    const caption = within(cellOf(row, "Name")).getByText(
      "Last used 28/09/2026 · Expires 31/10/2026",
    );
    expect(caption).toHaveAttribute("aria-hidden", "true");
  });

  it("keeps the full name on a name too long for its column", async () => {
    vi.stubGlobal("fetch", listBackend([USED]));
    render("agents");
    expect(await screen.findByText("Scout")).toHaveAttribute("title", "Scout");
  });
});

describe("PassportCard: this window", () => {
  it("shows the allowance closest to its limit under the name, and every allowance when opened", async () => {
    vi.stubGlobal(
      "fetch",
      listBackend([{ ...USED, usage: busyUsage }, UNUSED]),
    );
    const user = userEvent.setup();
    render("agents");
    const busy = (await screen.findByText("Scout")).closest("tr");
    const idle = screen.getByText("Night runner").closest("tr");
    if (!(busy && idle)) {
      throw new Error("the passport rows are not rendered");
    }
    // Under the name, because the row has no width for a column of its own.
    expect(cellOf(busy, "Name")).toHaveTextContent("Changes200 of 200Stopped");
    expect(within(cellOf(busy, "Name")).getAllByRole("meter")).toHaveLength(1);
    expect(within(cellOf(idle, "Name")).queryByRole("meter")).toBeNull();

    await user.click(
      screen.getByRole("button", {
        name: "Show this window’s usage for Scout",
      }),
    );

    for (const label of ["Sends", "Calls"]) {
      expect(screen.getByRole("meter", { name: label })).toBeTruthy();
    }
    // Once in the row, once among the three it opens onto.
    expect(screen.getAllByRole("meter", { name: "Changes" })).toHaveLength(2);
    // The opened row names the limit that stopped it, its ceiling and the reset.
    expect(
      screen.getByText(
        /Stopped by the changes limit: 200 of 200\..*2026.* UTC/,
      ),
    ).toBeTruthy();
  });

  it("shows no empty state over the toggle when every passport is revoked", async () => {
    const revoked = { ...UNUSED, revoked_at: "2026-09-30T08:00:00Z" };
    vi.stubGlobal("fetch", listBackend([revoked]));
    render("agents");

    const toggle = await screen.findByRole("button", {
      name: "Show 1 revoked passport",
    });
    const card = screen
      .getByRole("heading", { name: "Passports" })
      .closest("section");
    if (!card?.contains(toggle)) {
      throw new Error("the toggle is not inside the passports card");
    }
    expect(within(card).queryByText(englishCopy["common.empty"])).toBeNull();
  });

  it("keeps revoked passports out of sight until asked for", async () => {
    const revoked = { ...UNUSED, revoked_at: "2026-09-30T08:00:00Z" };
    vi.stubGlobal("fetch", listBackend([USED, revoked]));
    const user = userEvent.setup();
    render("agents");

    await screen.findByText("Scout");
    expect(screen.queryByText("Night runner")).toBeNull();

    await user.click(
      screen.getByRole("button", { name: "Show 1 revoked passport" }),
    );
    expect(screen.getByText("Night runner")).toBeTruthy();

    await user.click(
      screen.getByRole("button", {
        name: englishCopy["settings.passportsHideRevoked"],
      }),
    );
    expect(screen.queryByText("Night runner")).toBeNull();
  });
});
