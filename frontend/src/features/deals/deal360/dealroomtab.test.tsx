// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  focusManager,
  QueryClient,
  QueryClientProvider,
} from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { LocaleProvider, translate } from "../../../i18n";
import { en as englishCopy } from "../../../i18n/en";
import { WriteToProvider } from "../../../lib/writeto";
import { jsonResponse, stubWithSession } from "../../../testing/story-utils";
import { DealRoomTab } from "./dealroomtab";

// The deal record's own door into the Deal Room. It draws the room's band,
// what it still lacks, its brief, the documents, the conversation and who may
// enter. The room's settings open in a dialog.

type DealRoom = components["schemas"]["DealRoom"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function withProviders(node: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{node}</LocaleProvider>
    </QueryClientProvider>,
  );
}

function room(over: Partial<DealRoom> = {}): DealRoom {
  return {
    id: "room-1",
    deal_id: "deal-1",
    title: "Acme Expansion — Deal Room",
    state: "live",
    writable: true,
    source: "manual",
    version: 1,
    created_at: "2026-08-22T09:00:00Z",
    updated_at: "2026-08-22T09:00:00Z",
    ...over,
  } as DealRoom;
}

function roomRoutes(state: DealRoom["state"] = "live") {
  return {
    "GET /deal-rooms": () =>
      jsonResponse({ data: [room({ state })], page: { next_cursor: null } }),
    "GET /deal-rooms/room-1/participants": () =>
      jsonResponse({ data: [], page: {} }),
    "GET /deal-rooms/room-1/documents": () =>
      jsonResponse({ data: [], page: { next_cursor: null } }),
    "GET /deal-rooms/room-1/threads": () =>
      jsonResponse({ data: [], page: { next_cursor: null } }),
    "GET /deal-rooms/room-1/brief": () =>
      jsonResponse({
        room_id: "room-1",
        generated_at: "2026-10-22T09:00:00Z",
        generated_by: "deterministic",
        sentences: [],
      }),
  };
}

describe("DealRoomTab", () => {
  it("draws the room's band once the deal has one", async () => {
    stubWithSession(roomRoutes(), { deal_room: ["read", "update"] });
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    expect(
      await screen.findByRole("heading", {
        name: "Acme Expansion — Deal Room",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(translate("en", "roomtab.welcomeEmpty")),
    ).toBeInTheDocument();
  });

  it("offers to open a room when the deal has none", async () => {
    stubWithSession(
      { "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }) },
      { deal_room: ["read", "create"] },
    );
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    expect(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    ).toBeInTheDocument();
  });

  it("stops a room title at the length the room can hold", async () => {
    stubWithSession(
      { "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }) },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    expect(await screen.findByLabelText(/Room title/)).toHaveAttribute(
      "data-character-limit",
      "120",
    );
  });

  it("says the room title is required on Open, and sends nothing", async () => {
    const create = vi.fn(() => jsonResponse(room(), 201));
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "POST /deal-rooms": create,
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    const title = within(dialog).getByLabelText(/Room title/);
    await user.clear(title);
    await user.click(
      within(dialog).getByRole("button", {
        name: translate("en", "room.create.confirm"),
      }),
    );

    expect(within(dialog).getByText("Room title is required.")).toBeVisible();
    expect(title).toHaveFocus();
    expect(create).not.toHaveBeenCalled();
  });

  it("copies the picked room of another deal with the welcome the rep reviewed, and lets an empty title take the copied room's", async () => {
    const create = vi.fn((_body: unknown) => jsonResponse(room(), 201));
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "GET /search": () =>
          jsonResponse({
            data: [
              {
                type: "deal_room",
                id: "room-own",
                title: "Partner kit",
                deal_id: "deal-1",
              },
              {
                type: "deal_room",
                id: "room-master",
                title: "Partner kit",
                deal_id: "deal-9",
              },
            ],
            page: {},
          }),
        "GET /deal-rooms/room-master": () =>
          jsonResponse(
            room({
              id: "room-master",
              deal_id: "deal-9",
              welcome_message: "Welcome, Laura from Globex.",
            }),
          ),
        "POST /deal-rooms": create,
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText(englishCopy["room.create.copyLabel"]),
      "Partner",
    );
    // The room on this same deal is not offered.
    const offered = await within(dialog).findAllByRole("button", {
      name: "Partner kit",
    });
    expect(offered).toHaveLength(1);
    await user.click(
      within(dialog).getByRole("button", { name: "Partner kit" }),
    );
    expect(within(dialog).getByLabelText(/Room title/)).toHaveValue("");
    // The copied welcome is shown before the room exists, and the rep's change
    // is what the new room takes.
    const welcome = await within(dialog).findByLabelText(
      englishCopy["roompage.text.welcomeLabel"],
    );
    expect(welcome).toHaveValue("Welcome, Laura from Globex.");
    await user.clear(welcome);
    await user.type(welcome, "Welcome to Acme.");
    await user.click(
      within(dialog).getByRole("button", {
        name: translate("en", "room.create.confirm"),
      }),
    );

    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        {
          deal_id: "deal-1",
          source: "manual",
          source_room_id: "room-master",
          welcome_message: "Welcome to Acme.",
        },
        expect.anything(),
      ),
    );
  });

  // The search cannot leave this deal out, so a page holding only its own rooms
  // does not hide the rooms of other deals on the next page.
  it("reads on past a page of this deal's own rooms", async () => {
    let page = 0;
    stubWithSession(
      {
        "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }),
        "GET /search": () => {
          page += 1;
          return page === 1
            ? jsonResponse({
                data: [
                  {
                    type: "deal_room",
                    id: "room-own",
                    title: "Partner kit",
                    deal_id: "deal-1",
                  },
                ],
                page: { has_more: true, next_cursor: "next" },
              })
            : jsonResponse({
                data: [
                  {
                    type: "deal_room",
                    id: "room-master",
                    title: "Partner kit 2",
                    deal_id: "deal-9",
                  },
                ],
                page: { has_more: false, next_cursor: null },
              });
        },
      },
      { deal_room: ["read", "create"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText(englishCopy["room.create.copyLabel"]),
      "Partner",
    );

    expect(
      await within(dialog).findByRole("button", { name: "Partner kit 2" }),
    ).toBeVisible();
  });

  it("a reader who may not create is offered no way to open a room", async () => {
    stubWithSession(
      { "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }) },
      { deal_room: ["read"] },
    );
    const { container } = withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await waitFor(() => expect(container).toBeEmptyDOMElement());
  });
});

describe("DealRoomTab on a deal the reader may not change", () => {
  // Opening a room writes the deal, so the server refuses it to a reader the
  // deal's write gate refuses, whatever their room grant.
  it("offers no way to open a room", async () => {
    stubWithSession(
      { "GET /deal-rooms": () => jsonResponse({ data: [], page: {} }) },
      { deal_room: ["read", "create"] },
    );
    const { container } = withProviders(
      <DealRoomTab
        dealWritable={false}
        dealId="deal-1"
        dealName="Acme Expansion"
      />,
    );

    await waitFor(() => expect(container).toBeEmptyDOMElement());
    expect(
      screen.queryByRole("button", { name: englishCopy["room.create.open"] }),
    ).toBeNull();
  });
});

describe("the tab carries the room's own access list", () => {
  // On the tab, not in the record's details pane: the pane is shut when a
  // reader arrives, so a room they had just opened offered them no way to let
  // anybody into it.
  it("names who may enter once a room exists", async () => {
    stubWithSession(
      {
        "GET /deal-rooms": () =>
          jsonResponse({ data: [room()], page: { next_cursor: null } }),
        "GET /deal-rooms/room-1/participants": () =>
          jsonResponse({ data: [], page: {} }),
      },
      { deal_room: ["read", "update"] },
    );
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="BaymeOps" />,
    );

    expect(
      await screen.findByText(translate("en", "access.title")),
    ).toBeInTheDocument();
  });
});

describe("Manage room opens the room's settings", () => {
  it("saves the text first and the access verb last", async () => {
    const calls: string[] = [];
    stubWithSession(
      {
        ...roomRoutes(),
        "PATCH /deal-rooms/room-1": (body) => {
          calls.push(`PATCH ${JSON.stringify(body)}`);
          return jsonResponse(room({ title: "Rollout", version: 2 }));
        },
        "POST /deal-rooms/room-1/pause": () => {
          calls.push("POST pause");
          return jsonResponse(room({ state: "paused", version: 3 }));
        },
      },
      { deal_room: ["read", "update"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await user.click(
      await screen.findByRole("button", { name: "Manage room" }),
    );
    const title = await screen.findByLabelText(/Room title/);
    await user.clear(title);
    await user.type(title, "Rollout");
    await user.click(screen.getByRole("radio", { name: /Paused/ }));
    await user.click(
      screen.getByRole("button", { name: englishCopy["roomtab.manage.save"] }),
    );

    await waitFor(() =>
      expect(calls).toEqual([
        'PATCH {"title":"Rollout","welcome_message":null}',
        "POST pause",
      ]),
    );
  });

  it("warns before a room is closed", async () => {
    stubWithSession(roomRoutes(), { deal_room: ["read", "update"] });
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await user.click(
      await screen.findByRole("button", { name: "Manage room" }),
    );
    await user.click(await screen.findByRole("radio", { name: /Closed/ }));

    expect(
      screen.getByText(translate("en", "roompage.closeBody")),
    ).toBeInTheDocument();
  });

  it("resumes a paused room from its notice", async () => {
    const resumed = vi.fn(() => jsonResponse(room({ version: 2 })));
    stubWithSession(
      { ...roomRoutes("paused"), "POST /deal-rooms/room-1/resume": resumed },
      { deal_room: ["read", "update"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await user.click(await screen.findByRole("button", { name: "Resume" }));

    await waitFor(() => expect(resumed).toHaveBeenCalledTimes(1));
  });

  it("offers a reader who may not manage the room no way to its settings", async () => {
    stubWithSession(roomRoutes(), { deal_room: ["read"] });
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    expect(
      await screen.findByRole("heading", {
        name: "Acme Expansion — Deal Room",
      }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Manage room" })).toBeNull();
  });
});

describe("the tab says what the room still lacks", () => {
  it("counts the setup steps the room's records have done", async () => {
    stubWithSession(
      {
        ...roomRoutes(),
        "GET /deal-rooms": () =>
          jsonResponse({
            data: [room({ welcome_message: "Hello" })],
            page: { next_cursor: null },
          }),
      },
      { deal_room: ["read", "update"] },
    );
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    expect(
      await screen.findByText(translate("en", "roomtab.setup.title")),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        translate("en", "checklist.count", { done: "1", total: "4" }),
      ),
    ).toBeInTheDocument();
  });
});

describe("inviting from the setup list", () => {
  const AT = "2026-10-22T09:00:00Z";
  const seat = {
    id: "part-1",
    room_id: "room-1",
    full_name: "Dana Buyer",
    email: "dana@nordwind.example",
    capability: "comment",
    delivery_state: "delivered",
    has_signed_in: false,
    source: "manual",
    created_at: AT,
    updated_at: AT,
  };
  const issuedTitle = translate("en", "access.issued.title", {
    name: "Dana Buyer",
  });

  afterEach(() => focusManager.setFocused(undefined));

  // A room whose only open step is the invite. Once the invite is sent, the
  // seats read again with the new buyer in them.
  function stubLastStepRoom(roomReads: { failing: boolean }) {
    let invited = false;
    stubWithSession(
      {
        ...roomRoutes(),
        "GET /deal-rooms": () =>
          roomReads.failing
            ? jsonResponse({ title: "Unavailable", status: 503 }, 503)
            : jsonResponse({
                data: [room({ welcome_message: "Hello" })],
                page: { next_cursor: null },
              }),
        "GET /deal-rooms/room-1/participants": () =>
          jsonResponse({ data: invited ? [seat] : [], page: {} }),
        "GET /deal-rooms/room-1/documents": () =>
          jsonResponse({
            data: [
              {
                id: "doc-1",
                room_id: "room-1",
                attachment_id: "att-1",
                group_key: "legal",
                title: "MSA redline",
                filename: "msa-redline.docx",
                reaches_buyer: true,
                position: 0,
                source: "manual",
                created_at: AT,
                updated_at: AT,
              },
            ],
            page: { next_cursor: null },
          }),
        "GET /deal-rooms/room-1/threads": () =>
          jsonResponse({
            data: [
              {
                id: "thread-1",
                room_id: "room-1",
                state: "open",
                required_change: false,
                author: { name: "Dana Buyer", side: "buyer" },
                created_at: AT,
                comments: [],
              },
            ],
            page: { next_cursor: null },
          }),
        "POST /deal-rooms/room-1/participants": () => {
          invited = true;
          return jsonResponse(
            {
              participant: seat,
              credential: "one-time-credential",
              credential_expires_at: "2026-11-22T09:00:00Z",
              queued: false,
            },
            201,
          );
        },
      },
      { deal_room: ["read", "update"] },
    );
  }

  async function sendTheInviteStep(user: ReturnType<typeof userEvent.setup>) {
    const step = (
      await screen.findByText(translate("en", "roomtab.setup.invite"))
    ).closest("li");
    if (!step) {
      throw new Error("the invite step is not a list item");
    }
    await user.click(
      within(step).getByRole("button", {
        name: translate("en", "access.invite"),
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText(translate("en", "access.nameLabel"), {
        exact: false,
      }),
      "Dana Buyer",
    );
    await user.type(
      within(dialog).getByLabelText(translate("en", "access.emailLabel"), {
        exact: false,
      }),
      "dana@nordwind.example",
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: translate("en", "access.inviteConfirm"),
      }),
    );
    expect(await screen.findByText(issuedTitle)).toBeInTheDocument();
  }

  // The invite is the last step, so the list goes away once the seats are read
  // again. The one-time link must outlive it.
  it("keeps the issued link when the invite finishes the list", async () => {
    stubLastStepRoom({ failing: false });
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await sendTheInviteStep(user);

    await waitFor(() =>
      expect(
        screen.queryByText(translate("en", "roomtab.setup.title")),
      ).not.toBeInTheDocument(),
    );
    expect(screen.getByText(issuedTitle)).toBeInTheDocument();
  });

  // The rep leaves to paste the link, and coming back reads the room again.
  it("keeps the issued link when the room fails to read again", async () => {
    const roomReads = { failing: false };
    stubLastStepRoom(roomReads);
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await sendTheInviteStep(user);
    roomReads.failing = true;
    focusManager.setFocused(false);
    focusManager.setFocused(true);

    expect(
      await screen.findByText(translate("en", "common.error")),
    ).toBeInTheDocument();
    expect(screen.getByText(issuedTitle)).toBeInTheDocument();
  });
});

const LENA = {
  id: "p-1",
  room_id: "room-1",
  full_name: "Lena Vogt",
  email: "lena.vogt@example.com",
  capability: "comment",
  delivery_state: "delivered",
  has_signed_in: false,
  source: "manual",
  created_at: "2026-08-22T09:10:00Z",
  updated_at: "2026-08-24T14:02:00Z",
};

type BriefSentence = components["schemas"]["DealRoomBriefSentence"];

const REMIND: BriefSentence = {
  text: "Send Lena Vogt a short reminder to sign in.",
  nature: "recommendation",
  action: "email",
  evidence: [{ entity_type: "participant", entity_id: "p-1" }],
};

function briefRoutes(sentences: readonly BriefSentence[]) {
  return {
    ...roomRoutes(),
    "GET /deal-rooms/room-1/participants": () =>
      jsonResponse({ data: [LENA], page: {} }),
    "GET /deal-rooms/room-1/brief": () =>
      jsonResponse({
        room_id: "room-1",
        generated_at: "2026-10-22T09:00:00Z",
        generated_by: "deterministic",
        sentences,
      }),
  };
}

describe("the room brief", () => {
  it("draws each sentence with what it was written from", async () => {
    stubWithSession(
      {
        ...roomRoutes(),
        "GET /deal-rooms/room-1/participants": () =>
          jsonResponse({
            data: [
              {
                id: "p-1",
                room_id: "room-1",
                full_name: "Lena Vogt",
                email: "lena.vogt@example.com",
                capability: "comment",
                delivery_state: "delivered",
                has_signed_in: true,
                source: "manual",
                created_at: "2026-08-22T09:10:00Z",
                updated_at: "2026-08-24T14:02:00Z",
              },
            ],
            page: {},
          }),
        "GET /deal-rooms/room-1/brief": () =>
          jsonResponse({
            room_id: "room-1",
            generated_at: "2026-10-22T09:00:00Z",
            generated_by: "deterministic",
            sentences: [
              {
                text: "Lena Vogt asked for a new link.",
                nature: "fact",
                evidence: [{ entity_type: "participant", entity_id: "p-1" }],
              },
            ],
          }),
      },
      { deal_room: ["read", "update"] },
    );
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    expect(
      await screen.findByText("Lena Vogt asked for a new link."),
    ).toBeInTheDocument();
    expect(
      await screen.findByText(
        translate("en", "roomtab.brief.from", { sources: "Lena Vogt" }),
      ),
    ).toBeInTheDocument();
  });

  it("offers Draft email only under a recommendation to write", async () => {
    const writeTo = vi.fn();
    stubWithSession(
      briefRoutes([
        { ...REMIND, text: "Lena Vogt has not signed in.", nature: "fact" },
        { ...REMIND, text: "Call Lena Vogt.", action: undefined },
        REMIND,
      ]),
      { deal_room: ["read", "update"] },
    );
    withProviders(
      <WriteToProvider writeTo={writeTo}>
        <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />
      </WriteToProvider>,
    );

    await screen.findByText("Call Lena Vogt.");
    const buttons = await screen.findAllByRole("button", {
      name: "Draft email",
    });
    expect(buttons).toHaveLength(1);
    await userEvent.setup().click(buttons[0]);
    expect(writeTo).toHaveBeenCalledWith({
      entityType: "deal",
      entityId: "deal-1",
      address: "lena.vogt@example.com",
      draftIntent: REMIND.text,
    });
  });

  it("offers no Draft email when the cited buyer's access was taken back", async () => {
    stubWithSession(
      {
        ...briefRoutes([REMIND]),
        "GET /deal-rooms/room-1/participants": () =>
          jsonResponse({
            data: [{ ...LENA, revoked_at: "2026-09-01T09:00:00Z" }],
            page: {},
          }),
        "GET /deals/deal-1/coverage": () =>
          jsonResponse({
            sections_omitted: [],
            stakeholders: [
              { contact_id: "c-9", contact_name: "Ana Ruiz", role: "champion" },
            ],
          }),
        "GET /contacts/c-9": () =>
          jsonResponse({ id: "c-9", primary_email: "ana.ruiz@example.com" }),
      },
      { deal_room: ["read", "update"] },
    );
    withProviders(
      <WriteToProvider writeTo={vi.fn()}>
        <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />
      </WriteToProvider>,
    );

    expect(await screen.findByText(REMIND.text)).toBeInTheDocument();
    // The deal's own recipient reads in two requests; the wait covers them.
    await expect(
      screen.findByRole("button", { name: "Draft email" }, { timeout: 1000 }),
    ).rejects.toThrow();
  });

  it("offers no Draft email when the sentence cites more than one buyer", async () => {
    const MARK = {
      ...LENA,
      id: "p-2",
      full_name: "Mark Lee",
      email: "mark.lee@example.com",
    };
    const both = (lena: typeof LENA) => ({
      ...briefRoutes([
        {
          ...REMIND,
          evidence: [
            { entity_type: "participant", entity_id: "p-1" },
            { entity_type: "participant", entity_id: "p-2" },
          ],
        },
      ]),
      "GET /deal-rooms/room-1/participants": () =>
        jsonResponse({ data: [lena, MARK], page: {} }),
    });
    for (const lena of [
      LENA,
      { ...LENA, revoked_at: "2026-09-01T09:00:00Z" },
    ]) {
      stubWithSession(both(lena), { deal_room: ["read", "update"] });
      withProviders(
        <WriteToProvider writeTo={vi.fn()}>
          <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />
        </WriteToProvider>,
      );
      expect(
        await screen.findByText("Lena Vogt, Mark Lee", { exact: false }),
      ).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Draft email" })).toBeNull();
      cleanup();
    }
  });

  it("draws nothing for a room with nothing to say", async () => {
    stubWithSession(roomRoutes(), { deal_room: ["read", "update"] });
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await screen.findByRole("heading", { name: "Acme Expansion — Deal Room" });
    await waitFor(() =>
      expect(
        screen.queryByText(translate("en", "roomtab.brief.title")),
      ).toBeNull(),
    );
  });
});

describe("a room buyers cannot simply walk into says so", () => {
  it.each([
    ["closed", "roompage.banner.closed"],
    ["expired", "roompage.banner.expired"],
    ["archived", "roompage.banner.archived"],
  ] as const)(
    "names a %s room's state, with the way to its settings",
    async (state, key) => {
      stubWithSession(roomRoutes(state), { deal_room: ["read", "update"] });
      withProviders(
        <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
      );

      expect(await screen.findByText(translate("en", key))).toBeInTheDocument();
      expect(
        screen.getAllByRole("button", { name: "Manage room" }).length,
      ).toBeGreaterThan(1);
    },
  );
});

describe("the settings dialog's access changes", () => {
  it("sets the end date before it closes the room", async () => {
    const calls: string[] = [];
    stubWithSession(
      {
        ...roomRoutes(),
        "PUT /deal-rooms/room-1/expiry": (body) => {
          calls.push(`PUT ${JSON.stringify(body)}`);
          return jsonResponse(room({ version: 2 }));
        },
        "POST /deal-rooms/room-1/close": () => {
          calls.push("POST close");
          return jsonResponse(room({ state: "closed", version: 3 }));
        },
      },
      { deal_room: ["read", "update"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await user.click(
      await screen.findByRole("button", { name: "Manage room" }),
    );
    await user.type(
      await screen.findByRole("textbox", { name: /Access ends on/ }),
      "31/12/2026{Tab}",
    );
    await user.click(screen.getByRole("radio", { name: /Closed/ }));
    await user.click(
      screen.getByRole("button", { name: englishCopy["roomtab.manage.save"] }),
    );

    await waitFor(() =>
      expect(calls).toEqual([
        'PUT {"expires_at":"2026-12-31T23:59:59.000Z"}',
        "POST close",
      ]),
    );
  });
});

describe("an expired room takes a later end date", () => {
  it("leaves only the end date open, and saves it", async () => {
    const calls: string[] = [];
    stubWithSession(
      {
        ...roomRoutes("expired"),
        "PUT /deal-rooms/room-1/expiry": (body) => {
          calls.push(`PUT ${JSON.stringify(body)}`);
          return jsonResponse(room({ version: 2 }));
        },
      },
      { deal_room: ["read", "update"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await user.click(
      (await screen.findAllByRole("button", { name: "Manage room" }))[0],
    );
    expect(
      await screen.findByText(translate("en", "roomtab.manage.expiredHint")),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/Room title/)).toBeDisabled();
    await user.type(
      screen.getByRole("textbox", { name: /Access ends on/ }),
      "31/12/2026{Tab}",
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["roomtab.manage.save"] }),
    );

    await waitFor(() =>
      expect(calls).toEqual(['PUT {"expires_at":"2026-12-31T23:59:59.000Z"}']),
    );
  });
});

describe("the brief follows the room", () => {
  it("is written again after a thread is posted", async () => {
    const briefReads = vi.fn(() =>
      jsonResponse({
        room_id: "room-1",
        generated_at: "2026-10-22T09:00:00Z",
        generated_by: "deterministic",
        sentences: [],
      }),
    );
    stubWithSession(
      {
        ...roomRoutes(),
        "GET /deal-rooms/room-1/brief": briefReads,
        "POST /deal-rooms/room-1/threads": () =>
          jsonResponse({ id: "th-1", room_id: "room-1", comments: [] }),
      },
      { deal_room: ["read", "update"] },
    );
    const user = userEvent.setup();
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );

    await user.type(
      await screen.findByLabelText("New thread"),
      "Is the go-live date fixed?",
    );
    await user.click(screen.getByRole("button", { name: "Post" }));

    await waitFor(() => expect(briefReads).toHaveBeenCalledTimes(2));
  });
});

it.each([true, false])(
  "asks only a room editor to repair an unavailable contact: %s",
  async (writable) => {
    stubWithSession(
      {
        ...roomRoutes(),
        "GET /deal-rooms": () =>
          jsonResponse({
            data: [room({ needs_steward: true, writable })],
            page: {},
          }),
      },
      { deal_room: ["read", "update"] },
    );
    withProviders(
      <DealRoomTab dealWritable dealId="deal-1" dealName="Acme Expansion" />,
    );
    await screen.findByRole("heading", { name: "Acme Expansion — Deal Room" });
    expect(
      screen.queryByText(englishCopy["room.stewardNeeded.title"]) !== null,
    ).toBe(writable);
  },
);
