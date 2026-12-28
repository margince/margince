// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactFilesTab } from "./contactfiles";

// The contact's own file library — its own fetch, distinct from the 360's
// composite read, so its own set of stories: rows present, an unfiltered
// empty library, a read that failed and can be retried, and the upload the
// header band offers in every one of those states to a reader who may write.

const meta: Meta = {
  title: "Records/Contact 360/Files tab",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Attachment = components["schemas"]["Attachment"];

const page = { has_more: false, next_cursor: null };

const files: Attachment[] = [
  {
    id: "f-1",
    filename: "Lebenslauf.pdf",
    title: "CV — updated",
    category: "other",
    doc_state: "current",
    created_at: "2026-08-01T09:00:00Z",
    entity_type: "contact",
    entity_id: "p-1",
    source: "upload",
    captured_by: "human:u-1",
  },
  {
    id: "f-2",
    filename: "nda_signed.pdf",
    category: "legal",
    created_at: "2026-08-05T09:00:00Z",
    entity_type: "contact",
    entity_id: "p-1",
    source: "upload",
    captured_by: "human:u-1",
  },
];

// The second page of the same library, filed a year earlier — same shape as
// the rows above, which is the point: another page reads as more of the list.
const olderFiles: Attachment[] = files.map((file, index) => ({
  ...file,
  id: `f-old-${index}`,
  filename: `2025_${file.filename}`,
  title: null,
  created_at: "2025-03-14T09:00:00Z",
}));

function Files({
  data,
  writable = true,
}: Readonly<{ data: Attachment[]; writable?: boolean }>) {
  installFetchStub({
    "GET /me": meRoute({ contact: ["update"] }),
    "GET /attachments": () => jsonResponse({ data, page }),
  });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 840 }}>
        <ContactFilesTab
          contactId="p-1"
          contactName="Dana Buyer"
          writable={writable}
        />
      </div>
    </StoryProviders>
  );
}

export const Populated: Story = {
  render: () => <Files data={files} />,
};

// An unfiltered zero is this contact's own emptiness — the tab has no filter
// to clear, so an empty page is always this state. The upload is still offered:
// an empty library is the state the verb exists to leave.
export const Empty: Story = { render: () => <Files data={[]} /> };

// A contact this reader may only view: the files stay, their verbs and the
// uploads do not. The page's head says why.
export const ViewOnly: Story = {
  render: () => <Files data={files} writable={false} />,
};
export const EmptyViewOnly: Story = {
  render: () => <Files data={[]} writable={false} />,
};

// The upload the header band opens — the ACCOUNT library's own dialog, anchored
// on this contact. It asks no "about" question: a deal hangs off a company, and
// nothing on a contact's page names one.
export const Uploading: Story = {
  render: () => <Files data={files} />,
  play: async ({ canvasElement }) => {
    // state: the upload dialog opens from the add button, which no prop presses
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: englishCopy["docs.add.action"],
      }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("heading", {
      name: englishCopy["docs.add.action"],
    });
  },
};

// The older files behind the first page: the tab says the list is cut and
// offers the walk that finishes it, so the truncation is a step rather than a
// dead end. Click "Load more" to see the second page arrive and both the
// sentence and the button go.
export const Paged: Story = {
  render: () => {
    let served = 0;
    installFetchStub({
      "GET /me": meRoute({ contact: ["update"] }),
      "GET /attachments": () => {
        served += 1;
        return served === 1
          ? jsonResponse({
              data: files,
              page: { has_more: true, next_cursor: "cur-2" },
            })
          : jsonResponse({ data: olderFiles, page });
      },
    });
    return (
      <StoryProviders>
        <div style={{ maxWidth: 640 }}>
          <ContactFilesTab contactId="p-1" contactName="Dana Buyer" writable />
        </div>
      </StoryProviders>
    );
  },
};

export const Failed: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["update"] }),
      "GET /attachments": () =>
        jsonResponse({ title: "Error", status: 500 }, 500),
    });
    return (
      <StoryProviders>
        <div style={{ maxWidth: 640 }}>
          <ContactFilesTab contactId="p-1" contactName="Dana Buyer" writable />
        </div>
      </StoryProviders>
    );
  },
};
