// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import type { RecordGrant } from "./share.parts";
import { RevokeGrantDialog } from "./sharerevoke";

const meta: Meta = {
  title: "Patterns/Share record revoke",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const GRANT: RecordGrant = {
  id: "g-1",
  record_type: "deal",
  record_id: "d-1",
  subject_type: "user",
  subject_id: "u-2",
  access: "read",
  granted_by: "u-1",
  reason: "Compliance review",
  expires_at: null,
  created_at: "2026-06-22T14:08:00Z",
  version: 1,
};

export const Question: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      "DELETE /record-grants/g-1": () =>
        jsonResponse(
          { title: "Conflict", status: 409, code: "version_skew" },
          409,
        ),
    });
    return (
      <StoryProviders>
        <RevokeGrantDialog
          grants={[GRANT]}
          revoking={{ id: "g-1", subjectName: "Mor Adler" }}
          grantsKey={["record-grants", "deal", "d-1"]}
          recordName="BÄR Pharma — Packaging QA"
          onClose={() => {}}
          returnFocusTo={() => null}
        />
      </StoryProviders>
    );
  },
};

export const ChangedSinceOpened: Story = {
  ...Question,
  play: async ({ canvasElement }) => {
    // state: the refusal shows only after the revoke is confirmed and turned down.
    const dialog = await within(canvasElement.ownerDocument.body).findByRole(
      "dialog",
    );
    await userEvent.click(
      within(dialog).getByRole("button", { name: englishCopy["share.revoke"] }),
    );
    await within(dialog).findByText(englishCopy["share.versionSkew"]);
  },
};
