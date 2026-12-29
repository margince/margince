// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { takesPress } from "../../design-system/pressable";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { BackfillPanel } from "./backfill";

// BackfillPanel stories for the fe-uat render gate, one per branch the panel
// covers. The ordinary setup/running/done/error/cancelled run is seeded via
// `initial`, as the import dialog on a Connections account mounts it off the
// embedded CaptureConnection.backfill. The rest are a provider with no
// Backfiller, a stalled running run, and a refused window narrowing.

type BackfillStatus = components["schemas"]["BackfillStatus"];
type Provider = components["schemas"]["CaptureConnection"]["provider"];

function panelStory(
  provider: Provider,
  initial: BackfillStatus,
  routes: Record<string, (body: unknown) => Response> = {},
  fileFirst = false,
) {
  return () => {
    // The poll a live run starts must answer with the same row it was seeded
    // from: left to the stub's fallback it came back as an empty page, and a
    // couple of seconds into the story every live variant collapsed into a
    // finished run with no counts.
    installFetchStub({
      [`GET /connectors/${provider}/backfill`]: () => jsonResponse(initial),
      // Start waits for the folder listing, so every story answers it.
      [`GET /connectors/${provider}/backfill/folders`]: () =>
        jsonResponse({ folders: [], partial: false }),
      ...routes,
    });
    return (
      <StoryProviders>
        <BackfillPanel
          provider={provider}
          initial={initial}
          fileFirst={fileFirst}
          onClose={() => undefined}
        />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof BackfillPanel> = {
  title: "Settings/You/Connections/Backfill",
  component: BackfillPanel,
};
export default meta;
type Story = StoryObj<typeof BackfillPanel>;

export const Setup: Story = {
  render: panelStory(
    "gmail",
    { state: "none" },
    {
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse({
          window: "6m",
          estimated_messages: 1234,
          after_date: "2026-01-23",
          computed_at: "2026-07-23T10:00:00Z",
        }),
    },
  ),
};

// A run that moved a moment ago, so it keeps the progress bar rather than the
// staleness note. Shared by the variants below, which need this same live state.
const RUNNING: BackfillStatus = {
  state: "running",
  backfill_id: "018f3a1b-0000-7000-8000-0000000000b1",
  window: "6m",
  estimated_messages: 400,
  counts: {
    captured: 128,
    contacts_created: 47,
    companies_created: 12,
    messages_scanned: 150,
  },
  updated_at: new Date().toISOString(),
};

const DONE: BackfillStatus = {
  state: "done",
  counts: {
    captured: 512,
    contacts_created: 90,
    companies_created: 20,
    messages_scanned: 600,
  },
};

export const Running: Story = { render: panelStory("gmail", RUNNING) };

export const Done: Story = { render: panelStory("gmail", DONE) };

// The live run in dark: neutral Panel, the grey live "Reading" badge, the Meter.
export const RunningDark: Story = {
  globals: { theme: "dark" },
  render: panelStory("gmail", RUNNING),
};

// The finished run in dark: the same neutral Panel, no tint for "done".
export const DoneDark: Story = {
  globals: { theme: "dark" },
  render: panelStory("gmail", DONE),
};

// The live run at 390px: the StatStrip folds its cards to rows, and the badge
// stays in the panel head.
export const RunningPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: panelStory("gmail", RUNNING),
};

export const ErrorState: Story = {
  render: panelStory("gmail", {
    state: "error",
    counts: { captured: 40, contacts_created: 9 },
    last_error_class: "auth",
  }),
};

// An Outlook mailbox opened from the account menu's PST item.
export const FileFirst: Story = {
  render: panelStory("graph", { state: "none" }, {}, true),
};

// A file run that stopped on an error and kept its place: Continue starts it
// again with the stored file, so nothing is uploaded twice.
const FILE_RUN: BackfillStatus = {
  state: "error",
  file_name: "archive.pst",
  file_ref: "ref-1",
  folder_ids: ["11"],
  resumable: true,
  counts: { captured: 40, messages_scanned: 55 },
};

export const ResumableFileRun: Story = {
  render: panelStory("graph", FILE_RUN),
};

export const FileContinueRefused: Story = {
  render: panelStory("graph", FILE_RUN, {
    "POST /connectors/graph/backfill/file/start": () =>
      jsonResponse(
        { title: "Conflict", status: 409, code: "backfill_running" },
        409,
      ),
  }),
  play: async ({ canvasElement }) => {
    // state: the refusal exists only after Continue is pressed
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["backfill.resumeCta"],
      }),
    );
  },
};

export const Cancelled: Story = {
  render: panelStory("gmail", {
    state: "cancelled",
    counts: { captured: 20, messages_scanned: 40 },
  }),
};

// The stopped run, and the way back out of it: pressing "Start a new import"
// puts the window picker in front of the reader again, opened on the window
// that ran. Without it, stopping once left the mailbox with no path to a
// second import at all.
export const RestartAfterCancel: Story = {
  render: panelStory(
    "gmail",
    {
      state: "cancelled",
      window: "12m",
      counts: { captured: 20, messages_scanned: 40 },
    },
    {
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse({
          window: "12m",
          estimated_messages: 890,
          computed_at: "2026-07-23T10:00:00Z",
        }),
    },
  ),
  play: async ({ canvasElement }) => {
    // state: the new import's estimate arrives once Start a new import is pressed
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: /Start a new import/ }),
    );
    await canvas.findByText("890 emails in that time.");
  },
};

// A running run whose updated_at hasn't moved in 20 minutes: the progress
// bar stops claiming motion and the panel says when it last actually moved.
export const Stale: Story = {
  render: panelStory("gmail", {
    state: "running",
    estimated_messages: 400,
    counts: { captured: 40, messages_scanned: 40 },
    updated_at: new Date(Date.now() - 20 * 60_000).toISOString(),
  }),
};

// No provider-side message count to divide by: absolute counts only, never
// a percentage over a guess.
export const NullEstimate: Story = {
  render: panelStory("gmail", {
    state: "running",
    estimated_messages: null,
    counts: { captured: 12 },
  }),
};

// IMAP has no Backfiller: the setup screen's auto-preview hits
// connector_unsupported. The panel states the capability gap plainly instead of
// rendering a window picker that can only fail again.
export const Unsupported: Story = {
  render: panelStory(
    "imap",
    { state: "none" },
    {
      "POST /connectors/imap/backfill/preview": () =>
        jsonResponse({ code: "connector_unsupported" }, 422),
    },
  ),
};

// A prior wider run already covers more history than the newly-picked window
// would. Start refuses with window_narrowing, and the panel explains the
// widen-only rule rather than a generic failure.
export const Narrowing: Story = {
  render: panelStory(
    "gmail",
    { state: "none" },
    {
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse({
          window: "3m",
          estimated_messages: 200,
          computed_at: "2026-07-23T10:00:00Z",
        }),
      "POST /connectors/gmail/backfill": () =>
        jsonResponse({ code: "window_narrowing" }, 409),
    },
  ),
  play: async ({ canvasElement }) => {
    // state: the refusal arrives once the start is pressed
    const canvas = within(canvasElement);
    const start = await canvas.findByRole("button", {
      name: englishCopy["backfill.startCta"],
    });
    // Start waits for the folder listing, so a press before then does nothing.
    await waitFor(() => expect(takesPress(start)).toBe(true));
    await userEvent.click(start);
    await canvas.findByText(/already went back further/i);
  },
};

export const CappedHistory: Story = {
  render: panelStory(
    "gmail",
    { state: "none" },
    {
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse({
          window: "6m",
          after_date: "2026-01-23",
          computed_at: "2026-07-23T10:00:00Z",
          estimated_messages: 20000,
          estimate_is_floor: true,
          estimated_cost_minor: 300,
          currency: "USD",
        }),
    },
  ),
};

export const CappedHistoryDark: Story = {
  ...CappedHistory,
  globals: { theme: "dark" },
};

export const InternalHistoryOffered: Story = {
  render: panelStory(
    "gmail",
    { state: "none" },
    {
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse({
          window: "6m",
          estimated_messages: 1234,
          after_date: "2026-01-23",
          computed_at: "2026-07-23T10:00:00Z",
          internal_mail: {
            preview_token: "owner-preview",
            received_after: "2026-01-23T00:00:00Z",
            folders: ["Customer Operations"],
          },
        }),
    },
  ),
};

// The mailbox has more folders than the listing reached: the picker names the
// folders it found and says the list is not complete.
export const FolderListPartial: Story = {
  render: panelStory(
    "graph",
    { state: "none" },
    {
      "GET /connectors/graph/backfill/folders": () =>
        jsonResponse({
          folders: [
            { id: "f-customers", path: "Customers", message_count: 120 },
            { id: "f-acme", path: "Customers/Acme", message_count: 45 },
          ],
          partial: true,
        }),
      "POST /connectors/graph/backfill/preview": () =>
        jsonResponse({
          window: "6m",
          estimated_messages: 300,
          computed_at: "2026-07-23T10:00:00Z",
        }),
    },
  ),
  play: async ({ canvasElement }) => {
    // state: the folder listing arrives after mount
    const canvas = within(canvasElement);
    await canvas.findByText(englishCopy["backfill.foldersPartial"]);
    await canvas.findByRole("checkbox", {
      name: /Customers\/Acme \(45 in all\)/,
    });
  },
};

// The folder listing fails: the picker names the failure and offers a retry,
// and the retry reads the listing again.
export const FolderListFailed: Story = {
  render: panelStory(
    "graph",
    { state: "none" },
    {
      "GET /connectors/graph/backfill/folders": () =>
        jsonResponse({ title: "Unavailable", status: 503 }, 503),
      "POST /connectors/graph/backfill/preview": () =>
        jsonResponse({
          window: "6m",
          estimated_messages: 300,
          computed_at: "2026-07-23T10:00:00Z",
        }),
    },
  ),
  play: async ({ canvasElement }) => {
    // state: the folder listing is refused after mount
    const canvas = within(canvasElement);
    await canvas.findByText(englishCopy["backfill.foldersFailed"]);
    await canvas.findByRole("button", {
      name: englishCopy["backfill.foldersRetry"],
    });
  },
};
