// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Panel } from "../design-system/panel";
import { useT } from "../i18n";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { ShareAccessRow } from "./share.accessrow";
import type { RecordGrant } from "./share.parts";
import "./share.css";

const meta: Meta = {
  title: "Patterns/Share record access row",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const COLLEAGUE: RecordGrant = {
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

const TEAM_UNTIL_AUGUST: RecordGrant = {
  ...COLLEAGUE,
  id: "g-2",
  subject_type: "team",
  subject_id: "t-1",
  access: "write",
  reason: null,
  expires_at: "2026-08-31T21:59:59Z",
};

function Row({
  grant,
  mayRevoke,
}: Readonly<{ grant: RecordGrant; mayRevoke: boolean }>) {
  const t = useT();
  return (
    <Panel title={t("share.whoHasAccess")}>
      <ShareAccessRow
        grant={grant}
        recordName="BÄR Pharma — Packaging QA"
        mayRevoke={mayRevoke}
        onRevoke={() => {}}
      />
    </Panel>
  );
}

function accessRow(grant: RecordGrant, mayRevoke: boolean): Story {
  return {
    render: () => {
      installFetchStub({
        "GET /me": meRoute({ deal: ["read", "update"] }),
        "GET /users/names": () =>
          jsonResponse({
            data: [
              { id: "u-1", display_name: "Priya Nair" },
              { id: "u-2", display_name: "Mor Adler" },
            ],
          }),
        "GET /teams": () =>
          jsonResponse({
            data: [{ id: "t-1", name: "Deal Desk", member_count: 4 }],
            page: { next_cursor: null, has_more: false },
          }),
      });
      return (
        <StoryProviders>
          <Row grant={grant} mayRevoke={mayRevoke} />
        </StoryProviders>
      );
    },
  };
}

export const ColleagueWithRead = accessRow(COLLEAGUE, true);

export const TeamWithWriteAndAnEndDate = accessRow(TEAM_UNTIL_AUGUST, true);

export const ReaderWhoMayNotRevoke = accessRow(COLLEAGUE, false);
