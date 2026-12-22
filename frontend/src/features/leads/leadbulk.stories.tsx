// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadBulkBar } from "./leadbulk";

// The bulk bar over selected leads: the count, the owner picker and its verb,
// and More, which holds Disqualify. It renders inside ListTable's bulk-bar slot
// on the leads list; here it stands alone over two selected rows so its states
// are visible. Disqualify asks its reason in its own dialog.
const meta: Meta = {
  title: "Records/Leads/Bulk bar",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const leads = [
  {
    id: "l-1",
    full_name: "Jonas Petersen",
    email: "jonas@nordwind.example",
    status: "contacted" as const,
    score: 72,
    source: "manual",
    captured_by: "human:u1",
    version: 3,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
  {
    id: "l-2",
    full_name: "Otto Fischer",
    email: "otto@fischer.example",
    status: "new" as const,
    score: 40,
    source: "webform",
    captured_by: "human:u1",
    version: 7,
    created_at: "2026-01-02T00:00:00Z",
    updated_at: "2026-01-02T00:00:00Z",
  },
];

// The administered close reasons, as a fresh installation ships them. The
// retired row is served too: an inactive reason may not be applied to a new
// close, so the bar must not offer it.
const reasons = [
  { id: "r-1", label: "Not a fit", active: true },
  { id: "r-2", label: "No budget", active: true },
  { id: "r-3", label: "Duplicate", active: true },
  { id: "r-4", label: "Wrong region (retired)", active: false },
].map((reason, i) => ({
  ...reason,
  sort_order: (i + 1) * 10,
  system: true,
  lead_count: 0,
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
}));

// The session names the viewer, whom the owner picker lists first. The bar
// reads no grant, so the session holds none.
const session = meRoute({});

function stubBulkRoutes(): void {
  installFetchStub({
    "GET /me": session,
    "GET /users": () =>
      jsonResponse({
        data: [
          { id: "u-1", email: "lena@x.test", display_name: "Lena Fischer" },
          { id: "u-2", email: "mia@x.test", display_name: "Mia Berg" },
        ],
        page: { next_cursor: null, has_more: false },
      }),
    "GET /lead-disqualify-reasons": () => jsonResponse({ data: reasons }),
  });
}

function Bar({ dormant = false }: { dormant?: boolean }) {
  return (
    <StoryProviders>
      <div className="lt-bulkbar">
        <LeadBulkBar
          canDisqualify
          leads={
            dormant
              ? leads.map((row) => ({
                  ...row,
                  source: "import",
                  status: "new",
                  assessment_status: "dormant",
                  writable: true,
                }))
              : leads
          }
          onDone={() => undefined}
        />
      </div>
    </StoryProviders>
  );
}

export const TwoSelected: Story = {
  render: () => {
    stubBulkRoutes();
    return <Bar />;
  },
};

// The listbox and the dialog are portalled to document.body, so neither is
// inside the story canvas: reaching for them through `canvasElement` finds nothing.
async function openDisqualify(canvasElement: HTMLElement, verb: string) {
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: englishCopy["bulk.moreVerbs"],
    }),
  );
  await userEvent.click(
    await within(document.body).findByRole("button", { name: verb }),
  );
  return within(await within(document.body).findByRole("dialog"));
}

export const OwnerPicked: Story = {
  render: () => {
    stubBulkRoutes();
    return <Bar />;
  },
  play: async ({ canvasElement }) => {
    // state: the owner is picked from the list by presses
    await userEvent.click(
      await within(canvasElement).findByLabelText(englishCopy["bulk.owner"]),
    );
    await userEvent.click(
      await within(document.body).findByRole("option", { name: "Mia Berg" }),
    );
  },
};

export const ReasonPicked: Story = {
  render: () => {
    stubBulkRoutes();
    return <Bar />;
  },
  play: async ({ canvasElement }) => {
    // state: the dialog opens from More, and the reason is picked by presses
    const dialog = await openDisqualify(
      canvasElement,
      englishCopy["lead.bulkDisqualify"],
    );
    await userEvent.click(await dialog.findByLabelText("Reason"));
    await userEvent.click(
      await within(document.body).findByRole("option", { name: "No budget" }),
    );
    // The picker shows the reason too, so the sentence is matched whole.
    await dialog.findByText(
      englishCopy["lead.bulkDisqualifyBody"].replace("{reason}", "No budget"),
    );
  },
};

// Nothing administered to answer with: the picker is empty and the confirm
// stays refused. Better than a batch closed with a null reason, and the state an
// operator sees if they retire every reason in Settings › Data model.
export const NoReasonsAdministered: Story = {
  render: () => {
    installFetchStub({
      "GET /me": session,
      "GET /users": () =>
        jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        }),
      "GET /lead-disqualify-reasons": () => jsonResponse({ data: [] }),
    });
    return <Bar />;
  },
  play: async ({ canvasElement }) => {
    // state: the dialog opens from More
    await openDisqualify(canvasElement, englishCopy["lead.bulkDisqualify"]);
  },
};

export const DormantReview: Story = {
  render: () => {
    stubBulkRoutes();
    return <Bar dormant />;
  },
  play: async ({ canvasElement }) => {
    // state: review opens from More, then a reason is picked
    const dialog = await openDisqualify(
      canvasElement,
      englishCopy["lead.reviewArchive"],
    );
    await userEvent.click(await dialog.findByLabelText("Reason"));
    await userEvent.click(
      await within(document.body).findByRole("option", { name: "Not a fit" }),
    );
  },
};
