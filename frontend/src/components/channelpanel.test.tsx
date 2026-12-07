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
import type { components } from "../api/schema";
import { pickOption } from "../design-system/select-testing";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { ChannelPanel } from "./channelpanel";

type ChannelLinkState = components["schemas"]["ChannelLinkState"];

const DEAL_ID = "018f3a1b-0000-7000-8000-00000000c001";
const LINK_PATH = `/v1/channel-links/deal/${DEAL_ID}`;

const link: components["schemas"]["ChannelLink"] = {
  id: "018f3a1b-0000-7000-8000-00000000c101",
  provider: "dispact",
  native_identity: true,
  channel_slug: "deal-acme-renewal",
  channel_name: "Acme renewal",
  channel_url: "https://chat.example.com/acme/channels/deal-acme-renewal",
  verbosity: "important",
  status: "active",
  deal_id: DEAL_ID,
  created_at: "2026-11-02T09:00:00Z",
};

const endedSync: NonNullable<ChannelLinkState["last_sync"]> = {
  provider: "dispact",
  ended_at: "2026-11-02T08:00:00Z",
  retained_messages: 2,
  confirmed_redactions: 0,
  unverified_withdrawals: 0,
  unconfirmed_deliveries: 0,
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

type Write = { method: string; body: unknown };

// The server as the panel meets it: GET answers `state`, and each write is
// recorded and answered by `answer`, which may move `state` on.
function stubServer(
  initial: ChannelLinkState,
  answer: (write: Write) => Response = () =>
    new Response(null, { status: 204 }),
  service: components["schemas"]["MessengerService"] = {
    active_provider: "dispact",
    providers: ["dispact"],
  },
) {
  let state = initial;
  const writes: Write[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      if (path === "/v1/messenger/service") return jsonResponse(service);
      if (path === `${LINK_PATH}/channels` && request.method === "GET") {
        return jsonResponse({
          channels: [
            { slug: "deal-acme-renewal", name: "deal-acme-renewal" },
            { slug: "deal-globex", name: "deal-globex" },
          ],
        });
      }
      if (path === `${LINK_PATH}/delivery-preview` && request.method === "GET")
        return jsonResponse({
          link_id: link.id,
          version: 1,
          provider: link.provider,
          workspace: "Example",
          channel_name: link.channel_name,
          audience: [{ id: "member-1", name: "Deal owner" }],
          overview_text: "Deal overview",
          update_text: "",
          pending_updates: 0,
          excluded_updates: 0,
          verbosity: link.verbosity,
          message_detail: "brief",
        } satisfies components["schemas"]["ChannelDeliveryPreview"]);
      if (path !== LINK_PATH) {
        throw new Error(`unstubbed: ${request.method} ${path}`);
      }
      if (request.method === "GET") return jsonResponse(state);
      const text = await request.text();
      const write = {
        method: request.method,
        body: text ? JSON.parse(text) : null,
      };
      writes.push(write);
      const response = answer(write);
      if (response.ok && response.status !== 204) {
        state = (await response.clone().json()) as ChannelLinkState;
      }
      return response;
    }),
  );
  return writes;
}

function render(ui: ReactNode) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const view = rtlRender(
    <QueryClientProvider client={queryClient}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
  return { ...view, queryClient };
}

function renderPanel(canEdit = true) {
  return render(
    <ChannelPanel recordType="deal" recordId={DEAL_ID} canEdit={canEdit} />,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("ChannelPanel", () => {
  it("hides the card when no chat bot is connected", async () => {
    stubServer({ state: "off" });
    const { container, queryClient } = renderPanel();
    await waitFor(() => {
      expect(
        queryClient.getQueryState(["channel-link", "deal", DEAL_ID])?.status,
      ).toBe("success");
    });
    expect(container).toBeEmptyDOMElement();
  });

  it("shows one ended-sync notice when the record has no replacement channel", async () => {
    stubServer({ state: "none", last_sync: endedSync });
    renderPanel();
    const user = userEvent.setup();
    const notices = await screen.findAllByText(
      englishCopy["channelEnded.title"],
    );
    expect(notices).toHaveLength(1);
    expect(
      screen.getByText(englishCopy["channelEnded.retention"]),
    ).toBeInTheDocument();
    const history = screen.getByText(englishCopy["channelLink.syncDetails"]);
    expect(history.closest("summary")).toHaveAttribute(
      "aria-expanded",
      "false",
    );
    expect(
      await screen.findByRole("button", {
        name: englishCopy["channelLink.linkExisting"],
      }),
    ).toBeInTheDocument();
    await user.click(history);
    expect(history.closest("summary")).toHaveAttribute("aria-expanded", "true");
    expect(
      screen.getByText(englishCopy["channelEnded.noRead"]),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        englishCopy["channelEnded.retained_other"].replace("{count}", "2"),
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/edited to remove content/)).toBeNull();
  });

  it("explains that sync ended with the messaging service disconnected", async () => {
    stubServer({ state: "off", last_sync: endedSync });
    renderPanel();
    expect(
      await screen.findByText(englishCopy["channelEnded.title"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", {
        name: englishCopy["channelLink.linkExisting"],
      }),
    ).toBeNull();
  });

  it("hides copy details and warnings in the read-only view", async () => {
    stubServer({
      state: "none",
      last_sync: { ...endedSync, unverified_withdrawals: 1 },
    });
    const user = userEvent.setup();
    renderPanel(false);
    await user.click(
      await screen.findByText(englishCopy["channelLink.syncDetails"]),
    );
    expect(
      screen.getByText(englishCopy["channelEnded.noRead"]),
    ).toBeInTheDocument();
    expect(screen.queryByText(/CRM posts kept/)).toBeNull();
    expect(
      screen.queryByText(englishCopy["channelEnded.checkPosts"]),
    ).toBeNull();
  });

  it.each([
    { unconfirmed_deliveries: 0, delivery_error: "delivery_unknown" },
    { unconfirmed_deliveries: 1 },
  ] satisfies Partial<NonNullable<ChannelLinkState["sync"]>>[])(
    "shows one warning when either delivery signal is set (%j)",
    async (signals) => {
      stubServer({
        state: "linked",
        link,
        sync: {
          coverage_at: "2026-11-02T08:00:00Z",
          pending_conversations: 3,
          failed_conversations: 1,
          pending_crm_updates: 0,
          ...signals,
        },
      });
      const user = userEvent.setup();
      renderPanel();
      expect(
        await screen.findByText(englishCopy["channelLink.deliveryUnconfirmed"]),
      ).toBeInTheDocument();
      expect(
        screen.queryByText(englishCopy["channelLink.outboundNeedsAttention"]),
      ).toBeNull();
      const details = screen.getByText(englishCopy["channelLink.syncDetails"]);
      expect(details.closest("summary")).toHaveAttribute(
        "aria-expanded",
        "false",
      );
      await user.click(details);
      expect(details.closest("summary")).toHaveAttribute(
        "aria-expanded",
        "true",
      );
      expect(
        screen.getByText(
          englishCopy["channelLink.conversationQueue"]
            .replace("{pending}", "3")
            .replace("{failed}", "1"),
        ),
      ).toBeInTheDocument();
    },
  );

  it("shows the replacement channel and offers a fresh review for CRM posts", async () => {
    const writes = stubServer({
      state: "linked",
      link: { ...link, send_crm_updates: false },
      last_sync: endedSync,
    });
    const user = userEvent.setup();
    renderPanel();
    expect(
      await screen.findByRole("link", {
        name: "Open Acme renewal in the team chat",
      }),
    ).toBeInTheDocument();
    expect(screen.queryByText(englishCopy["channelEnded.title"])).toBeNull();
    expect(
      screen.getByText(
        `${englishCopy["channelLink.readOn"]} · ${englishCopy["channelLink.postOff"]}`,
      ),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: englishCopy["channelPreview.title"] }),
    );
    expect(
      await screen.findByRole("dialog", {
        name: englishCopy["channelPreview.title"],
      }),
    ).toBeInTheDocument();
    expect(await screen.findByText("Deal owner")).toBeInTheDocument();
    expect(writes).toEqual([]);
  });

  it("keeps the warning about unresolved earlier posts after a relink", async () => {
    stubServer({
      state: "linked",
      link,
      last_sync: {
        ...endedSync,
        provider: "slack",
        unverified_withdrawals: 1,
      },
    });
    renderPanel();
    expect(
      await screen.findByText(
        englishCopy["channelEnded.checkPreviousPosts"].replace(
          "{provider}",
          "Slack",
        ),
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(englishCopy["channelEnded.title"])).toBeNull();
  });

  it.each([
    { name: "a read-only viewer", canEdit: false, link },
    {
      name: "a channel that cannot post",
      canEdit: true,
      link: {
        ...link,
        provider: "teams" as const,
        can_send_crm_updates: false,
      },
    },
    {
      name: "a channel that needs confirmation",
      canEdit: true,
      link: { ...link, native_identity: false },
    },
  ])("keeps the posting review shortcut hidden for $name", async (scenario) => {
    stubServer({
      state: "linked",
      link: { ...scenario.link, send_crm_updates: false },
      last_sync: endedSync,
    });
    renderPanel(scenario.canEdit);
    expect(
      await screen.findByRole("link", {
        name: "Open Acme renewal in the team chat",
      }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", {
        name: englishCopy["channelPreview.title"],
      }),
    ).toBeNull();
  });

  it("shows the current pause without the older ended-sync notice", async () => {
    stubServer({
      state: "paused",
      link: { ...link, status: "channel_gone", send_crm_updates: false },
      last_sync: endedSync,
    });
    renderPanel();
    expect(
      await screen.findByText(englishCopy["channelLink.paused"]),
    ).toBeInTheDocument();
    expect(screen.queryByText(englishCopy["channelEnded.title"])).toBeNull();
    expect(
      screen.queryByRole("button", {
        name: englishCopy["channelPreview.title"],
      }),
    ).toBeNull();
  });

  it("hides the card while checking whether a chat bot is connected", () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(() => new Promise<Response>(() => {})),
    );
    const { container } = renderPanel();
    expect(container).toBeEmptyDOMElement();
  });

  it.each([
    ["has no chat account", "not_in_chat", "channelLink.notInChat_one"],
    [
      "is outside the app audience",
      "not_in_audience",
      "channelLink.notInAudience_one",
    ],
    ["was not added", "not_added", "channelLink.notAdded_one"],
  ] as const)(
    "creates a channel and says the owner %s and was not made a channel owner",
    async (_, field, line) => {
      const writes = stubServer({ state: "none" }, () =>
        jsonResponse(
          {
            state: "linked",
            link,
            invites: {
              invited: 1,
              not_in_chat: 0,
              not_in_audience: 0,
              not_added: 0,
              skipped_over_cap: 0,
              [field]: 1,
              owner: "refused",
            },
          },
          201,
        ),
      );
      const user = userEvent.setup();
      renderPanel();
      await user.click(
        await screen.findByRole("button", {
          name: englishCopy["channelLink.create"],
        }),
      );
      expect(
        await screen.findByText(
          [
            englishCopy[line].replace("{count}", "1"),
            englishCopy["channelLink.ownerRefused"],
          ].join(" "),
        ),
      ).toBeInTheDocument();
      expect(writes).toEqual([
        { method: "POST", body: { mode: "create", provider: "dispact" } },
      ]);
    },
  );

  it("links an existing channel picked from the ones the bot is in, with the history summary asked for by default", async () => {
    const writes = stubServer({ state: "none" }, () =>
      jsonResponse({ state: "linked", link }, 201),
    );
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["channelLink.linkExisting"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByRole("checkbox", {
        name: englishCopy["channelLink.summarize"],
      }),
    ).toBeChecked();
    await user.type(
      within(dialog).getByLabelText("Channel name or link *"),
      "acme",
    );
    await user.click(
      await screen.findByRole("option", { name: /deal-acme-renewal/ }),
    );
    await pickOption(
      user,
      within(dialog).getByRole("combobox", {
        name: englishCopy["channelLink.verbosity"],
      }),
      englishCopy["channelLink.verbosity.silent"],
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["channelLink.linkCta"],
      }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(writes).toEqual([
      {
        method: "POST",
        body: {
          provider: "dispact",
          mode: "existing",
          channel: "deal-acme-renewal",
          verbosity: "silent",
          summarize_history: true,
        },
      },
    ]);
    expect(
      await screen.findByRole("link", {
        name: "Open Acme renewal in the team chat",
      }),
    ).toBeInTheDocument();
  });

  it("words a refused link in the reader's terms", async () => {
    stubServer({ state: "none" }, () =>
      jsonResponse(
        { code: "channel_bot_not_member", detail: "bot is not a member" },
        422,
      ),
    );
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["channelLink.linkExisting"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText("Channel name or link *"),
      "deal-acme-renewal",
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["channelLink.linkCta"],
      }),
    );
    expect(
      await within(dialog).findByText(
        englishCopy["channelLink.refused.botNotMember"],
      ),
    ).toBeInTheDocument();
  });

  it("names the audience setting when the chat leaves the member creating a channel out", async () => {
    stubServer({ state: "none" }, () =>
      jsonResponse(
        {
          code: "channel_member_not_in_app_audience",
          detail: "outside the app audience",
        },
        409,
      ),
    );
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["channelLink.create"],
      }),
    );
    expect(
      await screen.findByText(
        englishCopy["channelLink.refused.memberNotInAppAudience"],
      ),
    ).toBeInTheDocument();
  });

  it("tells the rep to rename the record when the chat refuses the channel name", async () => {
    stubServer({ state: "none" }, () =>
      jsonResponse(
        { code: "channel_name_refused", detail: "name refused" },
        422,
      ),
    );
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["channelLink.create"],
      }),
    );
    expect(
      await screen.findByText(englishCopy["channelLink.refused.nameRefused"]),
    ).toBeInTheDocument();
    expect(screen.queryByText(/try again/)).not.toBeInTheDocument();
  });

  it("offers to link the existing channel when a channel already holds the name", async () => {
    stubServer({ state: "none" }, () =>
      jsonResponse({ code: "channel_name_taken", detail: "name taken" }, 409),
    );
    const user = userEvent.setup();
    renderPanel();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["channelLink.create"],
      }),
    );
    expect(
      await screen.findByText(englishCopy["channelLink.refused.nameTaken"]),
    ).toBeInTheDocument();
    const refusal = await screen.findByRole("alert");
    await user.click(
      within(refusal).getByRole("button", {
        name: englishCopy["channelLink.linkExisting"],
      }),
    );
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("changes how much Margince posts into a linked channel", async () => {
    const writes = stubServer({ state: "linked", link }, (write) =>
      jsonResponse({
        state: "linked",
        link: { ...link, ...(write.body as object) },
      }),
    );
    const user = userEvent.setup();
    renderPanel();
    await user.click(await screen.findByRole("button", { name: "Manage" }));
    const verbosity = await screen.findByRole("combobox", {
      name: englishCopy["channelLink.verbosity"],
    });
    expect(verbosity).toHaveTextContent(
      englishCopy["channelLink.verbosity.important"],
    );
    await pickOption(
      user,
      verbosity,
      englishCopy["channelLink.verbosity.silent"],
    );
    await waitFor(() =>
      expect(writes).toEqual([
        {
          method: "PATCH",
          body: { verbosity: "silent", expected_link_id: link.id },
        },
      ]),
    );
    await waitFor(() =>
      expect(verbosity).toHaveTextContent(
        englishCopy["channelLink.verbosity.silent"],
      ),
    );
  });

  it.each(["everything", "milestones", "important", "silent"] as const)(
    "keeps the stored %s posting preference when opening Manage",
    async (verbosity) => {
      const writes = stubServer({
        state: "linked",
        link: { ...link, verbosity, message_detail: "full" },
      });
      const user = userEvent.setup();
      renderPanel();
      await user.click(await screen.findByRole("button", { name: "Manage" }));
      expect(screen.getAllByRole("combobox")).toHaveLength(1);
      expect(
        screen.getByRole("combobox", {
          name: englishCopy["channelLink.verbosity"],
        }),
      ).toHaveTextContent(englishCopy[`channelLink.verbosity.${verbosity}`]);
      expect(writes).toEqual([]);
    },
  );

  it("unlinks only after the reader confirms", async () => {
    const writes = stubServer({ state: "linked", link });
    const user = userEvent.setup();
    renderPanel();
    await user.click(await screen.findByRole("button", { name: "Manage" }));
    await user.click(
      await screen.findByRole("button", { name: "Unlink Acme renewal" }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: englishCopy["channelLink.unlinkTitle"],
    });
    expect(
      within(dialog).getByText(englishCopy["channelLink.unlinkBody"]),
    ).toBeInTheDocument();
    expect(writes).toEqual([]);
    await user.click(within(dialog).getByRole("button", { name: "Unlink" }));
    await waitFor(() =>
      expect(writes).toEqual([{ method: "DELETE", body: null }]),
    );
  });

  it("reports a pause and puts Unlink in Manage", async () => {
    stubServer({ state: "paused", link: { ...link, status: "channel_gone" } });
    renderPanel();
    expect(
      await screen.findByText(englishCopy["channelLink.paused"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Unlink Acme renewal" }),
    ).toBeNull();
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Manage" }));
    expect(
      screen.getByRole("button", { name: "Unlink Acme renewal" }),
    ).toBeVisible();
    expect(
      screen.getByRole("combobox", {
        name: englishCopy["channelLink.verbosity"],
      }),
    ).toBeDisabled();
  });

  it("switches each sync direction without changing the other", async () => {
    const writes = stubServer({ state: "linked", link }, (write) =>
      jsonResponse({
        state: "linked",
        link: { ...link, ...(write.body as object) },
      }),
    );
    const user = userEvent.setup();
    renderPanel();
    await user.click(await screen.findByRole("button", { name: "Manage" }));
    await user.click(
      screen.getByRole("switch", {
        name: englishCopy["channelLink.readDirection"],
      }),
    );
    await waitFor(() =>
      expect(writes).toEqual([
        {
          method: "PATCH",
          body: { save_channel_updates: false, expected_link_id: link.id },
        },
      ]),
    );
    await waitFor(() =>
      expect(
        screen.getByRole("switch", {
          name: englishCopy["channelLink.readDirection"],
        }),
      ).not.toBeChecked(),
    );
    expect(
      screen.getByRole("switch", {
        name: englishCopy["channelLink.postDirection"],
      }),
    ).toBeChecked();
  });

  it("offers no verb to a reader who may not edit the record", async () => {
    stubServer({ state: "linked", link });
    renderPanel(false);
    expect(
      await screen.findByText(/Recaps saved to History/),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Manage" })).toBeNull();
    expect(
      screen.queryByRole("button", { name: englishCopy["record.moreActions"] }),
    ).toBeNull();
  });

  it("offers no link verbs on an unlinked record to a reader who may not edit", async () => {
    stubServer({ state: "none" });
    renderPanel(false);
    expect(
      await screen.findByText(englishCopy["channelLink.none"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: englishCopy["channelLink.create"] }),
    ).toBeNull();
  });

  it("offers no channel to create while two services are connected and none is chosen", async () => {
    stubServer({ state: "none" }, undefined, {
      providers: ["dispact", "slack"],
    });
    renderPanel();
    expect(
      await screen.findByText(englishCopy["messenger.chooseService"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: englishCopy["channelLink.create"] }),
    ).toBeNull();
  });
});
