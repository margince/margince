// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { takesPress } from "../design-system/pressable";
import { useT } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import type { GrantSpec } from "../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../testing/story-utils";
import { ShareScreen } from "./share";
import { ShareScreenBody } from "./share.body";
import { ShareConfirmation } from "./share.confirmation";
import { RosterPicker, type RosterSubject, subjectKey } from "./share.parts";

// ShareScreen (AS-3/4/5) — record-level manual grants (A52/ADR-0039):
// empty roster (nothing to grant to yet), a roster that failed to load, a
// populated who-has-access list, the revoke confirm modal opened, and the four
// states a subject who ALREADY holds a grant introduced once the picker stopped
// refusing them — the level on the row, the reduce-access confirm, the honest
// "nothing changed", and the recipient's seat ceiling refusing a write.

const meta: Meta = {
  title: "Patterns/Share record",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

// Sharing a record asks the reader for that record kind's update.
const MAY_SHARE: GrantSpec = {
  contact: ["read", "update"],
  company: ["read", "update"],
  deal: ["read", "update"],
  lead: ["read", "update"],
  project: ["read", "update"],
};

function stubShare(routes: RouteMap) {
  installFetchStub({ "GET /me": meRoute(MAY_SHARE), ...routes });
}

export const CompanyContacts: Story = {
  render: () => {
    stubShare({
      "GET /users": () => jsonResponse(usersPage),
      "GET /teams": () => jsonResponse(teamsPage),
      "GET /companies": () =>
        jsonResponse({
          data: [{ id: "co-1", display_name: "Current employer" }],
          page: { has_more: false },
        }),
      "POST /companies/co-1/share-contacts": () =>
        jsonResponse({ shared: 3, skipped: 1 }),
    });
    return (
      <StoryProviders>
        <ShareScreenBody recordType="company" recordId="co-1" contactsOnly />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the counts show only after a team is picked, submitted and confirmed.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: /Deal Desk/ }),
    );
    await userEvent.click(canvas.getByTestId("share-grant-submit"));
    const dialog = await within(canvasElement.ownerDocument.body).findByRole(
      "dialog",
      { name: englishCopy["share.bulkConfirmTitle"] },
    );
    await userEvent.click(
      within(dialog).getByRole("button", { name: englishCopy["share.grant"] }),
    );
    await canvas.findByText("3 shared · 1 skipped");
  },
};
export const CompanyContactsDark: Story = {
  ...CompanyContacts,
  globals: { theme: "dark" },
};

const usersPage = {
  data: [
    { id: "u-1", display_name: "Priya Nair", email: "priya@example.com" },
    { id: "u-2", display_name: "Mor Adler", email: "mor@example.com" },
  ],
  page: { next_cursor: null, has_more: false },
};

const teamsPage = {
  data: [{ id: "t-1", name: "Deal Desk", member_count: 4 }],
  page: { next_cursor: null, has_more: false },
};

// The header renders <EntityRef kind="deal" id="d-1"> — without this stub the
// story shows the bare id, which isn't reviewable. Stub the record read so the
// name resolves exactly as it would in the app.
const deal = () =>
  jsonResponse({
    id: "d-1",
    name: "BÄR Pharma — Packaging QA",
    writable: true,
  });

const grant = {
  id: "g-1",
  record_type: "deal" as const,
  record_id: "d-1",
  subject_type: "user" as const,
  subject_id: "u-2",
  access: "read" as const,
  granted_by: "u-1",
  reason: "compliance review",
  expires_at: null,
  created_at: "2026-06-22T14:08:00Z",
  version: 1,
};

// The same grant one level up: the picker row and the who-has-access row both
// draw write in the accent tone, where read is the neutral badge.
const writeGrant = { ...grant, access: "write" as const };

// Either level, so one set of routes serves both — the fixtures fix their own
// `access` literal, and a story seeds the grant it is about.
type HeldGrant = typeof grant | typeof writeGrant;

// The routes every already-granted story shares: one grant on the record, and
// a POST that answers the way an idempotent create does — the same row
// restated, never a second grant. The screen reads nothing out of that body
// (it invalidates the list instead), so the answer is the row itself.
const reassertRoutes = (held: HeldGrant) => ({
  "GET /users": () => jsonResponse(usersPage),
  "GET /teams": () => jsonResponse(teamsPage),
  "GET /deals/d-1": deal,
  "GET /record-grants": () =>
    jsonResponse({
      data: [held],
      page: { next_cursor: null, has_more: false },
    }),
  "POST /record-grants": () => jsonResponse(held, 201),
});

// Pick the subject who already holds a grant. Its row carries the held level
// as a badge, which is what the picker used to hide behind a disabled row.
async function pickHolder(canvas: ReturnType<typeof within>) {
  await userEvent.click(
    await canvas.findByRole("button", { name: /Mor Adler/ }),
  );
}

export const EmptyRoster: Story = {
  render: () => {
    stubShare({
      "GET /users": () =>
        jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        }),
      "GET /teams": () =>
        jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        }),
      "GET /deals/d-1": deal,
      "GET /record-grants": () =>
        jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ShareScreen recordType="deal" recordId="d-1" />
      </StoryProviders>
    );
  },
};

// The colleague roster failed and teams loaded: the refusal says which half is
// missing, Retry sits under it, and the team that did load can still be picked.
export const RosterFailed: Story = {
  render: () => {
    stubShare({
      "GET /users": () =>
        jsonResponse({ title: "Server error", status: 500 }, 500),
      "GET /teams": () => jsonResponse(teamsPage),
      "GET /deals/d-1": deal,
      "GET /record-grants": () =>
        jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ShareScreen recordType="deal" recordId="d-1" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the failure shows once the stubbed roster read answers with an error.
    const canvas = within(canvasElement);
    await canvas.findByText(englishCopy["share.rosterErrorUsers"]);
    await canvas.findByRole("button", { name: "Retry" });
  },
};

export const WithAccessList: Story = {
  render: () => {
    stubShare({
      "GET /users": () => jsonResponse(usersPage),
      "GET /teams": () => jsonResponse(teamsPage),
      "GET /deals/d-1": deal,
      "GET /record-grants": () =>
        jsonResponse({
          data: [grant],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ShareScreen recordType="deal" recordId="d-1" />
      </StoryProviders>
    );
  },
};

export const RevokeConfirmOpen: Story = {
  render: () => {
    stubShare({
      "GET /users": () => jsonResponse(usersPage),
      "GET /teams": () => jsonResponse(teamsPage),
      "GET /deals/d-1": deal,
      "GET /record-grants": () =>
        jsonResponse({
          data: [grant],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ShareScreen recordType="deal" recordId="d-1" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the question opens only from a row's Revoke button.
    const canvas = within(canvasElement);
    const revokeButton = await canvas.findByTestId("revoke-grant");
    await userEvent.click(revokeButton);
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

// A subject holding WRITE, picked: the accent badge on their row, the same
// badge in the list below, and the form opened on what they hold rather than
// on the compose defaults.
export const HolderPicked: Story = {
  render: () => {
    stubShare(reassertRoutes(writeGrant));
    return (
      <StoryProviders>
        <ShareScreen recordType="deal" recordId="d-1" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the grant form offers its submit only once a holder is picked.
    const canvas = within(canvasElement);
    await pickHolder(canvas);
    await waitFor(() =>
      expect(takesPress(canvas.getByTestId("share-grant-submit"))).toBe(true),
    );
  },
};

// Reducing a colleague's level, asked before it happens: the one direction the
// actor may not have meant.
export const ReduceAccessConfirm: Story = {
  render: () => {
    stubShare(reassertRoutes(writeGrant));
    return (
      <StoryProviders>
        <ShareScreen recordType="deal" recordId="d-1" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the question opens only after a held level is lowered and submitted.
    const canvas = within(canvasElement);
    await pickHolder(canvas);
    await userEvent.click(canvas.getByRole("button", { name: "Read" }));
    await userEvent.click(canvas.getByTestId("share-grant-submit"));
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

// A re-assert that moved nothing. The list below is identical afterwards, so
// the screen says so instead of letting silence read as a change that landed.
export const NothingChanged: Story = {
  render: () => {
    stubShare(reassertRoutes(grant));
    return (
      <StoryProviders>
        <ShareScreen recordType="deal" recordId="d-1" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the notice shows only after a held grant is submitted unchanged.
    const canvas = within(canvasElement);
    await pickHolder(canvas);
    await userEvent.click(canvas.getByTestId("share-grant-submit"));
    await canvas.findByTestId("share-unchanged");
  },
};

// 403 seat_tier_insufficient: the ceiling binds the RECIPIENT's licence, so the
// refusal names their seat rather than reading as a permission problem of the
// actor's own.
export const SeatCeilingRefusal: Story = {
  render: () => {
    stubShare({
      ...reassertRoutes(grant),
      "POST /record-grants": () =>
        jsonResponse(
          {
            type: "about:blank",
            title: "Forbidden",
            status: 403,
            code: "seat_tier_insufficient",
            detail: "the seat ceiling refuses a write grant",
          },
          403,
        ),
    });
    return (
      <StoryProviders>
        <ShareScreen recordType="deal" recordId="d-1" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the refusal shows only after a write grant the server turns down.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: /Priya Nair/ }),
    );
    await userEvent.click(canvas.getByRole("button", { name: "Write" }));
    await userEvent.click(canvas.getByTestId("share-grant-submit"));
    await canvas.findByText(/read-only seat cannot hold write access/);
  },
};

export const BulkReplacement: Story = {
  render: () => (
    <StoryProviders>
      <ShareConfirmation
        draft={{
          subject: { id: "u-1", name: "Priya Nair", kind: "user", note: "" },
          access: "read",
          change: "new",
        }}
        bulk
        open
        onClose={() => {}}
        returnFocusTo={() => null}
        onConfirm={() => {}}
        pending={false}
        error={null}
      />
    </StoryProviders>
  ),
};
export const BulkReplacementDark: Story = {
  ...BulkReplacement,
  globals: { theme: "dark" },
};

const PRIYA: RosterSubject = {
  id: "u-1",
  name: "Priya Nair",
  note: "priya@example.com",
  kind: "user",
};
const ROSTER: RosterSubject[] = [
  PRIYA,
  { id: "u-2", name: "Mor Adler", note: "mor@example.com", kind: "user" },
  { id: "t-1", name: "Deal Desk", note: "4 members", kind: "team" },
];
const LOADED = { isPending: false, isError: false, refetch: () => {} };

function Roster({ teamsFailed }: Readonly<{ teamsFailed: boolean }>) {
  const t = useT();
  return (
    <RosterPicker
      usersQuery={LOADED}
      teamsQuery={{ ...LOADED, isError: teamsFailed }}
      partial={false}
      filteredRoster={
        teamsFailed ? ROSTER.filter(({ kind }) => kind === "user") : ROSTER
      }
      searching={false}
      held={new Map([[subjectKey("user", "u-2"), writeGrant]])}
      subject={PRIYA}
      t={t}
      onPick={() => {}}
    />
  );
}

/** Colleagues and a team in one list, each with its kind's icon. One is
 *  picked, and one already holds write access. */
export const RosterOfColleaguesAndTeams: Story = {
  render: () => {
    stubShare({});
    return (
      <StoryProviders>
        <Roster teamsFailed={false} />
      </StoryProviders>
    );
  },
};

/** The teams did not load, and the colleagues that did can still be picked. */
export const RosterWithoutItsTeams: Story = {
  render: () => {
    stubShare({});
    return (
      <StoryProviders>
        <Roster teamsFailed />
      </StoryProviders>
    );
  },
};
