/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en as englishCopy } from "../../i18n/en";
import { UsersAdminCard } from "./users-admin";
import {
  backend,
  HANDOVER_OWNED,
  render,
  rowMenu,
} from "./users-admin.testkit";

// Deactivating moves nothing a member owns. So the members screen says what is
// left behind and hands it to a colleague the server says may own records.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("handing over a member's work", () => {
  it("hands a deactivated member's records to a colleague who may own them", async () => {
    const user = userEvent.setup();
    const calls: { method: string; url: string; body?: unknown }[] = [];
    vi.stubGlobal("fetch", backend(calls));
    render(<UsersAdminCard />);
    await waitFor(() => expect(screen.getByText("Otto Off")).toBeTruthy());

    await user.click(
      (await rowMenu(user, "Otto Off")).getByText(
        englishCopy["users.handover.action"],
      ),
    );
    const dialog = await screen.findByRole("dialog");
    await waitFor(() =>
      expect(
        within(dialog).getByText(
          "Otto Off still owns 16 deals, 4 leads, 2 webhooks, 3 pending handoffs and 2 record responsibilities.",
        ),
      ).toBeTruthy(),
    );

    // Only colleagues the server marked assignable are offered: not the
    // member who left, not an invitation nobody redeemed.
    const receiver = within(dialog).getByRole("combobox", {
      name: /give it to/i,
    });
    await user.click(receiver);
    const listbox = await screen.findByRole("listbox");
    expect(
      within(listbox).queryByRole("option", { name: "Ivy Invited" }),
    ).toBeNull();
    expect(
      within(listbox).queryByRole("option", { name: "Otto Off" }),
    ).toBeNull();
    await user.click(
      within(listbox).getByRole("option", { name: "Ada Active" }),
    );
    await user.click(within(dialog).getByRole("button", { name: "Hand over" }));

    await waitFor(() =>
      expect(
        calls.find(
          (c) => c.method === "POST" && c.url.includes("/users/u-off/handover"),
        )?.body,
      ).toEqual({ to_user_id: "u-active" }),
    );
  });

  it("warns that drafts can be deleted, and says how many were", async () => {
    const user = userEvent.setup();
    const kit = backend([]);
    const nothing = { ...HANDOVER_OWNED, deal: 0, lead: 0, webhook: 0 };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const req =
          input instanceof Request ? input : new Request(String(input), init);
        if (req.url.includes("/handover") && req.method === "GET") {
          return Response.json({ owned: { ...nothing, mail_draft: 2 } });
        }
        if (req.url.includes("/handover") && req.method === "POST") {
          return Response.json({
            moved: { ...nothing, mail_draft: 1 },
            left: { ...nothing, sdr_handoff: 0, record_assignment: 0 },
            mail_draft_discarded: 1,
            left_records: [],
            left_records_more: 0,
          });
        }
        return kit(input, init);
      }),
    );
    render(
      <ToastProvider>
        <UsersAdminCard />
        <ToastRegion />
      </ToastProvider>,
    );
    await waitFor(() => expect(screen.getByText("Otto Off")).toBeTruthy());
    await user.click(
      (await rowMenu(user, "Otto Off")).getByText(
        englishCopy["users.handover.action"],
      ),
    );
    const dialog = await screen.findByRole("dialog");
    await waitFor(() =>
      expect(
        within(dialog).getByText(
          /If the colleague you pick already has a draft in the same place/,
        ),
      ).toBeTruthy(),
    );
    await user.click(
      within(dialog).getByRole("combobox", { name: /give it to/i }),
    );
    await user.click(
      within(await screen.findByRole("listbox")).getByRole("option", {
        name: "Ada Active",
      }),
    );
    await user.click(within(dialog).getByRole("button", { name: "Hand over" }));
    await waitFor(() =>
      expect(
        screen.getByText(
          /1 saved email draft was deleted, because Ada Active already had a draft in the same place\./,
        ),
      ).toBeTruthy(),
    );
  });

  it("says in the deactivate dialog what the member still owns", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", backend([]));
    render(<UsersAdminCard />);
    await waitFor(() => expect(screen.getByText("Ada Active")).toBeTruthy());

    await user.click(
      (await rowMenu(user, "Ada Active")).getByText("Deactivate"),
    );
    const dialog = await screen.findByRole("dialog");
    await waitFor(() =>
      expect(
        within(dialog).getByText(
          /Ada Active still owns 16 deals, 4 leads, 2 webhooks, 3 pending handoffs and 2 record responsibilities\./,
        ),
      ).toBeTruthy(),
    );
    expect(
      within(dialog).getByRole("button", {
        name: englishCopy["users.handover.action"],
      }),
    ).toBeTruthy();
  });

  it("says how many held conversations the receiver will read, and names none", async () => {
    const user = userEvent.setup();
    const kit = backend([]);
    const nothing = { ...HANDOVER_OWNED, deal: 0, lead: 0, webhook: 0 };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const req =
          input instanceof Request ? input : new Request(String(input), init);
        if (req.url.includes("/handover") && req.method === "GET") {
          return Response.json({
            owned: {
              ...nothing,
              sdr_handoff: 0,
              record_assignment: 0,
              held_mail: 3,
            },
          });
        }
        return kit(input, init);
      }),
    );
    render(<UsersAdminCard />);
    await waitFor(() => expect(screen.getByText("Otto Off")).toBeTruthy());
    await user.click(
      (await rowMenu(user, "Otto Off")).getByText(
        englishCopy["users.handover.action"],
      ),
    );
    const dialog = await screen.findByRole("dialog");

    await waitFor(() =>
      expect(
        within(dialog).getByText(
          /Otto Off also holds 3 business conversations back from the team\./,
        ),
      ).toBeTruthy(),
    );
    expect(within(dialog).queryByText(/owns no records/)).toBeNull();
  });

  it("offers the handover in the deactivate dialog when only held mail is left", async () => {
    const user = userEvent.setup();
    const kit = backend([]);
    const nothing = { ...HANDOVER_OWNED, deal: 0, lead: 0, webhook: 0 };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const req =
          input instanceof Request ? input : new Request(String(input), init);
        if (req.url.includes("/handover") && req.method === "GET") {
          return Response.json({
            owned: {
              ...nothing,
              sdr_handoff: 0,
              record_assignment: 0,
              held_mail: 1,
            },
          });
        }
        return kit(input, init);
      }),
    );
    render(<UsersAdminCard />);
    await waitFor(() => expect(screen.getByText("Ada Active")).toBeTruthy());

    await user.click(
      (await rowMenu(user, "Ada Active")).getByText("Deactivate"),
    );
    const dialog = await screen.findByRole("dialog");

    await waitFor(() =>
      expect(
        within(dialog).getByText(
          /Ada Active also holds 1 business conversation back from the team\./,
        ),
      ).toBeTruthy(),
    );
    expect(
      within(dialog).getByRole("button", {
        name: englishCopy["users.handover.action"],
      }),
    ).toBeTruthy();
  });

  it("keeps the dialog open and names each record that stayed, with its true reason", async () => {
    const user = userEvent.setup();
    const kit = backend([]);
    const nothing = { ...HANDOVER_OWNED, deal: 0, lead: 0, webhook: 0 };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const req =
          input instanceof Request ? input : new Request(String(input), init);
        if (req.url.includes("/handover") && req.method === "POST") {
          return Response.json({
            moved: nothing,
            left: { ...nothing, record_assignment: 1 },
            mail_draft_discarded: 0,
            left_records: [
              {
                record_type: "deal",
                record_id: "d-1",
                name: "Brandt renewal",
                stayed: "Account manager",
                reason: "receiver_cannot_edit",
              },
            ],
            left_records_more: 2,
          });
        }
        return kit(input, init);
      }),
    );
    render(
      <ToastProvider>
        <UsersAdminCard />
        <ToastRegion />
      </ToastProvider>,
    );
    await waitFor(() => expect(screen.getByText("Otto Off")).toBeTruthy());
    await user.click(
      (await rowMenu(user, "Otto Off")).getByText(
        englishCopy["users.handover.action"],
      ),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("combobox", { name: /give it to/i }),
    );
    await user.click(
      within(await screen.findByRole("listbox")).getByRole("option", {
        name: "Ada Active",
      }),
    );
    await user.click(within(dialog).getByRole("button", { name: "Hand over" }));

    const link = await within(dialog).findByRole("link", {
      name: "Brandt renewal",
    });
    expect(link.getAttribute("href")).toContain("#/deals/d-1");
    expect(
      within(dialog).getByText(/Account manager stayed with Otto Off\./),
    ).toBeTruthy();
    expect(
      within(dialog).getByText(
        /Ada Active cannot edit this deal\. Share it with Ada Active with edit rights, or pick someone else\./,
      ),
    ).toBeTruthy();
    expect(within(dialog).getByText("And 2 more records.")).toBeTruthy();
    expect(screen.queryByText(/You may not change these/)).toBeNull();
  });

  it("keeps the dialog open and shows the count when only unreadable records stayed", async () => {
    const user = userEvent.setup();
    const kit = backend([]);
    const nothing = { ...HANDOVER_OWNED, deal: 0, lead: 0, webhook: 0 };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const req =
          input instanceof Request ? input : new Request(String(input), init);
        if (req.url.includes("/handover") && req.method === "POST") {
          return Response.json({
            moved: nothing,
            left: { ...nothing, record_assignment: 2 },
            mail_draft_discarded: 0,
            left_records: [],
            left_records_more: 2,
          });
        }
        return kit(input, init);
      }),
    );
    render(<UsersAdminCard />);
    await waitFor(() => expect(screen.getByText("Otto Off")).toBeTruthy());
    await user.click(
      (await rowMenu(user, "Otto Off")).getByText(
        englishCopy["users.handover.action"],
      ),
    );
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("combobox", { name: /give it to/i }),
    );
    await user.click(
      within(await screen.findByRole("listbox")).getByRole("option", {
        name: "Ada Active",
      }),
    );
    await user.click(within(dialog).getByRole("button", { name: "Hand over" }));

    expect(
      await within(dialog).findByText("2 records stayed with Otto Off."),
    ).toBeTruthy();
  });
});
