// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { type Locale, translate } from "../i18n";
import {
  emptyPage,
  expectNameAndValueApart,
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { RecordHistory } from "./historyentries";

// The plain-language change list (B-EP09.x), on its own rather than behind
// RecordHistoryTab's SegmentedControl: history.stories.tsx already covers
// the tab's toggle and the field-diff half; this is the smaller surface
// historyentries.tsx exports directly, so its own story reads GET
// /records/{entity_type}/{id}/history the same way every screen story stubs
// an api route rather than mounting the field-history tab this panel never
// reaches.

function seedWorkspace() {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
}

const created = {
  id: "h1",
  actor_type: "human",
  actor_id: "u1",
  actor_name: "Demo Admin",
  action: "create",
  occurred_at: "2026-07-13T10:00:00Z",
  summary: "Demo Admin created the record",
};
const updated = {
  id: "h2",
  actor_type: "agent",
  actor_id: "sdr",
  on_behalf_of_name: "Anna Weber",
  action: "update",
  occurred_at: "2026-07-14T10:00:00Z",
  summary: "Overnight agent updated the record",
  before: { amount_minor: 2500000 },
  after: { amount_minor: 4150000 },
};
const viaClient = {
  id: "h3",
  actor_type: "agent",
  actor_id: "agent:p1",
  passport_id: "0199a000-0000-7000-8000-000000000001",
  on_behalf_of_name: "Ada Authority",
  agent_client: "Claude",
  action: "archive",
  occurred_at: "2026-07-15T10:00:00Z",
  summary: "Ada Authority, via Claude, archived the record",
};
const connector = {
  id: "h4",
  actor_type: "connector",
  actor_id: "connector:gmail",
  action: "update",
  occurred_at: "2026-07-15T11:00:00Z",
  summary: "Connector updated the record",
};
const system = {
  id: "h5",
  actor_type: "system",
  actor_id: "system",
  action: "restrict",
  occurred_at: "2026-07-15T12:00:00Z",
  summary: "System withheld the record",
};
const unrecorded = {
  id: "h6",
  actor_type: "agent",
  actor_id: "agent:p2",
  passport_id: "0199a000-0000-7000-8000-000000000002",
  action: "send_email",
  occurred_at: "2026-07-15T13:00:00Z",
  summary:
    "A machine with no recorded human authority sent an email for the record",
};
const everyActor = [unrecorded, system, connector, viaClient, updated, created];

function Panel({ locale = "en" }: Readonly<{ locale?: Locale }>) {
  return (
    <StoryProviders locale={locale}>
      <div style={{ maxWidth: 720 }}>
        <RecordHistory kind="deal" id="d1" currency="EUR" />
      </div>
    </StoryProviders>
  );
}

const meta: Meta<typeof Panel> = {
  title: "Records/Record 360/Record history/Changes list",
  component: Panel,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof Panel>;

// The timeline-plain layout this panel is named for: full-width sentences,
// ruled rows, each carrying its own date inline rather than in a gutter.
export const Entries: Story = {
  render: () => {
    seedWorkspace();
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /records/deal/d1/history": () =>
        jsonResponse({
          data: everyActor,
          page: { next_cursor: null, has_more: false },
        }),
    });
    return <Panel />;
  },
  play: async ({ canvasElement }) => {
    // browser: layout, a field's name and value sit apart
    await expectNameAndValueApart(canvasElement);
  },
};

// The same change list in dark. The agent-actor line reads "on behalf of" through
// the same indigo provenance token as light. So this story shows whether that
// tint still passes against the dark panel.
export const EntriesDark: Story = {
  ...Entries,
  globals: { theme: "dark" },
};

// The sentence and the fields it puts back read as one block.
export const UndoConfirm: Story = {
  render: () => {
    seedWorkspace();
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /records/deal/d1/history": () =>
        jsonResponse({
          data: [
            {
              ...updated,
              before: { amount_minor: 2500000, name: "Globex" },
              after: { amount_minor: 4150000, name: "Globex Renewal" },
              undoable: { undoable: true },
            },
            created,
          ],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <RecordHistory
          kind="deal"
          id="d1"
          currency="EUR"
          restore={{ version: 7, onRestored: () => {} }}
        />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the confirm opens only from the entry's Undo button.
    await userEvent.click(
      await within(canvasElement).findByRole("button", { name: "Undo" }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

const archivedLead = {
  ...created,
  id: "h7",
  action: "archive",
  occurred_at: "2026-07-16T10:00:00Z",
  summary: "Demo Admin archived the record",
  before: { status: "contacted" },
  after: { status: "disqualified" },
};
const reopenedLead = {
  ...created,
  id: "h8",
  action: "restore",
  occurred_at: "2026-07-17T10:00:00Z",
  summary: "Demo Admin restored the record",
  before: { status: "disqualified" },
  after: { status: "contacted" },
  left_behind: [{ kind: "list" }, { kind: "tag" }],
};

export const ReopenedLeadWithItemsLeftOff: Story = {
  render: () => {
    seedWorkspace();
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /records/lead/l1/history": () =>
        jsonResponse({
          data: [reopenedLead, archivedLead, created],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <div style={{ maxWidth: 720 }}>
          <RecordHistory kind="lead" id="l1" currency={null} />
        </div>
      </StoryProviders>
    );
  },
};

export const ReopenedLeadWithItemsLeftOffDark: Story = {
  ...ReopenedLeadWithItemsLeftOff,
  globals: { theme: "dark" },
};

export const PutBackWithItemsLeftOff: Story = {
  render: () => {
    seedWorkspace();
    const archived = {
      ...archivedLead,
      before: null,
      after: null,
      undoable: { undoable: true },
    };
    const restored = {
      ...reopenedLead,
      before: null,
      after: null,
      undid_audit_log_id: archived.id,
    };
    let pressed = false;
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /records/deal/d1/history": () =>
        jsonResponse({
          data: pressed ? [restored, archived] : [archived],
          page: { next_cursor: null, has_more: false },
        }),
      [`POST /records/deal/d1/history/${archived.id}/restore`]: () => {
        pressed = true;
        return jsonResponse(restored);
      },
    });
    return (
      <StoryProviders>
        <RecordHistory
          kind="deal"
          id="d1"
          currency="EUR"
          restore={{ version: 7, onRestored: () => {} }}
        />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // browser: css-visibility, the announcement takes no room beside the entry's line
    const canvas = within(canvasElement);
    await userEvent.click(await canvas.findByRole("button", { name: "Undo" }));
    const dialog = await within(canvasElement.ownerDocument.body).findByRole(
      "dialog",
    );
    await userEvent.click(within(dialog).getByRole("button", { name: "Undo" }));
    await waitFor(() => {
      const lines = canvas.getAllByText(/2 items could not come back/);
      const drawn = lines.filter(
        (line) => line.getBoundingClientRect().height > 1,
      );
      expect(lines).toHaveLength(2);
      expect(drawn).toHaveLength(1);
    });
  },
};

function stubEveryActor() {
  seedWorkspace();
  installFetchStub({
    "GET /me": meRoute({}),
    "GET /records/deal/d1/history": () =>
      jsonResponse({
        data: everyActor,
        page: { next_cursor: null, has_more: false },
      }),
  });
}

function viaClientLine(locale: Locale): string {
  const subject = translate(locale, "history.subject.viaClient", {
    name: viaClient.on_behalf_of_name,
    client: viaClient.agent_client,
  });
  return translate(locale, "history.verb.archive", { subject });
}

const viaClientLineShows =
  (locale: Locale): Story["play"] =>
  async ({ canvasElement }) => {
    // state: the entries load from the stubbed read after the panel mounts.
    await within(canvasElement).findByText(viaClientLine(locale));
  };

export const GermanReader: Story = {
  render: () => {
    stubEveryActor();
    return <Panel locale="de" />;
  },
  play: viaClientLineShows("de"),
};

export const VietnameseReader: Story = {
  render: () => {
    stubEveryActor();
    return <Panel locale="vi" />;
  },
  play: viaClientLineShows("vi"),
};

// German runs longest, so the phone is where a sentence would overflow.
export const GermanReaderPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => {
    stubEveryActor();
    return <Panel locale="de" />;
  },
  play: viaClientLineShows("de"),
};

// A contact that took in another: the survivor's History names the record
// folded in and what moved over, instead of printing a bare id.
export const MergedIn: Story = {
  render: () => {
    seedWorkspace();
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /records/contact/c1/history": () =>
        jsonResponse({
          data: [
            {
              id: "h3",
              actor_type: "human",
              actor_id: "u1",
              actor_name: "Demo Admin",
              action: "merge",
              occurred_at: "2026-07-15T10:00:00Z",
              summary: "Demo Admin merged the record",
              before: { merged_from_id: null, title: null },
              after: {
                merged_from_id: "0190a7f2-0000-7000-8000-0000000000a1",
                title: "Chief Merge Officer",
                relinked_emails: 2,
                relinked_phones: 0,
                relinked_relationships: 1,
                relinked_activity_links: 3,
              },
            },
            created,
          ],
          page: { next_cursor: null, has_more: false },
        }),
      "GET /contacts/0190a7f2-0000-7000-8000-0000000000a1": () =>
        jsonResponse({
          id: "0190a7f2-0000-7000-8000-0000000000a1",
          full_name: "Ann Smith",
        }),
    });
    return (
      <StoryProviders>
        <div style={{ maxWidth: 720 }}>
          <RecordHistory kind="contact" id="c1" currency={null} />
        </div>
      </StoryProviders>
    );
  },
};

// Nothing recorded for this record yet: the honest empty state, not a list
// with no rows in it.
export const Empty: Story = {
  render: () => {
    seedWorkspace();
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /records/deal/d1/history": () => jsonResponse(emptyPage),
    });
    return <Panel />;
  },
};
