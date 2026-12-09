// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { BackfillPanel } from "./backfill";
import { FilePick, FilePreview } from "./historyfile";

// The "Import a PST file" path of the import dialog, one story per state.
// The states are choosing the file, uploading it, each refusal and the preview.
// The rest are the start in flight and the file run on the ordinary run view.

type BackfillStatus = components["schemas"]["BackfillStatus"];

const meta = {
  title: "Settings/You/Connections/History file",
  component: FilePick,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof FilePick>;
export default meta;
type Story = StoryObj<typeof meta>;

const noop = () => undefined;
const PICK = { uploading: undefined, progress: 0, error: null, onPick: noop };

export const Idle: Story = { args: PICK };

export const Uploading: Story = {
  args: {
    ...PICK,
    uploading: new File(["x"], "archive.pst"),
    progress: 0.42,
  },
};

export const UploadingDark: Story = {
  globals: { theme: "dark" },
  args: { ...Uploading.args },
};

const refused = (error: string): Story => ({ args: { ...PICK, error } });

export const RefusedNotAPst = refused(en["backfill.pstError.notPst"]);
export const RefusedAnsi = refused(en["backfill.pstError.ansi"]);
export const RefusedEncrypted = refused(en["backfill.pstError.encrypted"]);
export const RefusedDamaged = refused(en["backfill.pstError.damaged"]);
export const RefusedTooManyItems = refused(en["backfill.pstError.tooMany"]);
export const RefusedTooLarge = refused(en["backfill.pstError.tooLarge"]);
export const RefusedUnsupported = refused(en["backfill.pstError.unsupported"]);
export const RefusedRunning = refused(en["backfill.pstError.running"]);
export const RefusedDark: Story = {
  globals: { theme: "dark" },
  ...refused(en["backfill.pstError.ansi"]),
};

const PREVIEW: components["schemas"]["HistoryFilePreview"] = {
  file_ref: "ref-1",
  file_name: "archive-2019.pst",
  size_bytes: 482_000_000,
  total_messages: 5200,
  selected_messages: 4000,
  folders: [
    { id: "1", path: "Inbox", messages: 3000, selected: true },
    { id: "2", path: "Inbox/Clients", messages: 1000, selected: true },
    { id: "3", path: "Deleted Items", messages: 1200, selected: false },
    { id: "4", path: "Sent Items", messages: 0, selected: false },
  ],
};
const PREVIEW_ARGS = {
  preview: PREVIEW,
  starting: false,
  startError: null,
  onStart: noop,
};

export const Preview: StoryObj<typeof FilePreview> = {
  render: () => <FilePreview {...PREVIEW_ARGS} />,
};
export const PreviewDark: StoryObj<typeof FilePreview> = {
  globals: { theme: "dark" },
  render: () => <FilePreview {...PREVIEW_ARGS} />,
};
export const Starting: StoryObj<typeof FilePreview> = {
  render: () => <FilePreview {...PREVIEW_ARGS} starting />,
};
export const StartRefused: StoryObj<typeof FilePreview> = {
  render: () => (
    <FilePreview
      {...PREVIEW_ARGS}
      startError={en["backfill.pstError.missing"]}
    />
  ),
};

const FILE_RUN: BackfillStatus = {
  state: "running",
  backfill_id: "018f3a1b-0000-7000-8000-0000000000b1",
  file_name: "archive-2019.pst",
  estimated_messages: 4000,
  counts: {
    captured: 900,
    contacts_created: 120,
    companies_created: 30,
    messages_scanned: 1000,
  },
  updated_at: new Date().toISOString(),
};

function runStory(initial: BackfillStatus) {
  return () => {
    installFetchStub({
      "GET /connectors/graph/backfill": () => jsonResponse(initial),
    });
    return (
      <StoryProviders>
        <BackfillPanel provider="graph" initial={initial} onClose={noop} />
      </StoryProviders>
    );
  };
}
export const FileRunRunning: StoryObj<typeof BackfillPanel> = {
  render: runStory(FILE_RUN),
};
export const FileRunRunningDark: StoryObj<typeof BackfillPanel> = {
  globals: { theme: "dark" },
  render: runStory(FILE_RUN),
};
export const FileRunFailed: StoryObj<typeof BackfillPanel> = {
  render: runStory({
    ...FILE_RUN,
    state: "error",
    resumable: true,
    last_error_class: "provider",
  }),
};
export const FileRunDone: StoryObj<typeof BackfillPanel> = {
  render: runStory({ ...FILE_RUN, state: "done" }),
};

// The setup of an Outlook mailbox: the window pick, with the file path beside it.
export const SetupWithFilePath: StoryObj<typeof BackfillPanel> = {
  render: () => {
    installFetchStub({
      "GET /connectors/graph/backfill": () => jsonResponse({ state: "none" }),
      "POST /connectors/graph/backfill/preview": () =>
        jsonResponse({
          window: "6m",
          estimated_messages: 1234,
          computed_at: "2026-07-23T10:00:00Z",
        }),
    });
    return (
      <StoryProviders>
        <BackfillPanel
          provider="graph"
          initial={{ state: "none" }}
          onClose={noop}
        />
      </StoryProviders>
    );
  },
};
