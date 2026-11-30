// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ToastProvider, ToastRegion } from "../design-system/toast";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { TagsPanel } from "./tagspanel";

export const COMPANY = "01a06151-0000-7000-8000-000000000001";

const KEY_ACCOUNT = {
  tag_id: "t-1",
  name: "Key Account",
  color: "amber",
  archived: false,
  assigned_at: "2026-03-03T10:00:00Z",
  assigned_by: { display_name: "Lena Fischer", kind: "human" },
};

const CHURN_RISK = {
  tag_id: "t-2",
  name: "Churn Risk",
  color: "rose",
  archived: false,
  assigned_at: "2026-02-01T10:00:00Z",
  assigned_by: { display_name: "Lars Becker", kind: "human" },
};

const REMOVE = `DELETE /tags/${KEY_ACCOUNT.tag_id}/apply`;
const RESTORE = `POST /tags/${KEY_ACCOUNT.tag_id}/apply/restore`;

/** A company's tags panel over a server that removes and restores Key Account. */
export function Served({
  restore,
  retired = false,
}: Readonly<{ restore?: () => Response; retired?: boolean }>) {
  const removable = { ...KEY_ACCOUNT, archived: retired };
  let carried = [removable, CHURN_RISK];
  installFetchStub({
    "GET /me": meRoute({ tag: ["read"] }),
    [`GET /records/company/${COMPANY}/tags`]: () =>
      jsonResponse({ data: carried, withheld: false }),
    [REMOVE]: () => {
      carried = [CHURN_RISK];
      return jsonResponse({ audit_id: "0199a000-0000-7000-8000-0000000000a1" });
    },
    [RESTORE]: () => {
      if (restore) {
        return restore();
      }
      carried = [removable, CHURN_RISK];
      return jsonResponse({});
    },
  });
  return (
    <StoryProviders>
      <ToastProvider>
        <TagsPanel entityType="company" entityID={COMPANY} canEdit />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
}
