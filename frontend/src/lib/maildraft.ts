// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { api } from "../api/client";
import type { components } from "../api/schema";
import { throwProblem } from "./problem";

// The read of a saved draft. The composer and the contact page share its cache
// key, so a save or a send in the composer updates the page.

export type MailDraft = components["schemas"]["MailDraft"];
type MailDraftAnchorType = components["schemas"]["MailDraftAnchorType"];

export type SavedDraftAnchor = Readonly<{
  type: MailDraftAnchorType;
  id: string;
}>;

export function draftKey(anchor: SavedDraftAnchor | null) {
  return ["mail-draft", anchor?.type ?? "", anchor?.id ?? ""] as const;
}

// No draft here is 204. An anchor this reader can no longer see is 404, and
// reads as no draft too, so a draft never outlives its author's access.
export async function readDraft(
  anchor: SavedDraftAnchor,
): Promise<MailDraft | null> {
  const { data, error, response } = await api.GET("/mail-drafts", {
    params: { query: { anchor_type: anchor.type, anchor_id: anchor.id } },
  });
  // absent-404: an anchor the reader can no longer see reads as no draft, so
  // the compose window opens empty rather than reporting a failure.
  if (response.status === 204 || response.status === 404) return null;
  if (!response.ok) throwProblem(error || {});
  return isMailDraft(data) ? data : null;
}

// A 200 is read as a draft only when it has a draft's shape. An answer that is
// not one (a proxy's page, a fixture's catch-all) restores nothing.
export function isMailDraft(value: MailDraft | undefined): value is MailDraft {
  return (
    typeof value?.id === "string" &&
    typeof value.body === "string" &&
    typeof value.subject === "string" &&
    Array.isArray(value.to) &&
    Array.isArray(value.cc) &&
    Array.isArray(value.bcc)
  );
}
