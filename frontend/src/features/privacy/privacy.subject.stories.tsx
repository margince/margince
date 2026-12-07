// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import type { DataSubjectRequest } from "./privacy.requests";
import { DsrSubjectActions } from "./privacy.subject";

// What an access request offers beside its subject: the data package. A
// refused download says why under the button.
const ACCESS: DataSubjectRequest = {
  id: "d1",
  kind: "access",
  subject_ref: "00000000-0000-4000-8000-0000000000c1",
  subject_label: null,
  subject_kind: null,
  status: "open",
  due_at: "2099-10-01T00:00:00Z",
  due_overridden: false,
  dispute_open: false,
  subject_erased: false,
  resolution_removed: false,
  created_at: "2026-08-01T00:00:00Z",
  updated_at: "2026-08-01T00:00:00Z",
};

function Actions({ refuse = false }: Readonly<{ refuse?: boolean }>) {
  installFetchStub({
    "GET /data-subject-requests/d1/package": () =>
      refuse
        ? jsonResponse(
            {
              title: "Forbidden",
              status: 403,
              detail: "Only an administrator may export a subject's data.",
            },
            403,
          )
        : jsonResponse({}),
  });
  return (
    <StoryProviders>
      <DsrSubjectActions dsr={ACCESS} canWork />
    </StoryProviders>
  );
}

const meta: Meta = {
  title: "Settings/Compliance/Privacy and retention/Subject actions",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const PackageAvailable: Story = { render: () => <Actions /> };

export const PackageRefused: Story = {
  render: () => <Actions refuse />,
  play: async ({ canvasElement }) => {
    // state: the refusal exists only after the download is pressed
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: englishCopy["privacy.downloadPackage"],
      }),
    );
    await canvas.findByText(englishCopy["privacy.packageFailed"]);
  },
};
