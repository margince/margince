// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { translate } from "../i18n";
import { activityTimeline } from "./activitytimeline";

type Activity = components["schemas"]["Activity"];

const t = ((
  key: Parameters<typeof translate>[1],
  values?: Record<string, string>,
) => translate("en", key, values)) as never;

function message(extra: Partial<Activity>): Activity {
  return {
    id: "m",
    kind: "message",
    occurred_at: "2026-12-11T08:45:00Z",
    occurred_precision: "instant",
    links: [],
    source: "connector:zalo_oa",
    is_done: false,
    offers_email: false,
    created_at: "2026-12-11T08:45:00Z",
    updated_at: "2026-12-11T08:45:00Z",
    captured_by: "connector:zalo_oa",
    ...extra,
  } as Activity;
}

const entryOf = (activity: Activity) =>
  activityTimeline([activity], undefined, undefined, { t, locale: "en" })[0];

const photo = { id: "p1", filename: "photo.jpg", content_type: "image/jpeg" };

describe("a chat message that carried files", () => {
  it("is titled by its kind, not by the placeholder naming its file", () => {
    const entry = entryOf(message({ body: "[image]", message_files: [photo] }));
    expect(entry?.title).toBe(translate("en", "timeline.kind.message"));
    expect(entry?.messageFiles).toEqual([photo]);
  });

  it("keeps a caption as its title", () => {
    expect(
      entryOf(message({ body: "Ảnh sản phẩm", message_files: [photo] }))?.title,
    ).toBe("Ảnh sản phẩm");
  });

  it("carries the file a reply the team sent from Margince", () => {
    const sentFile = { id: "f1", filename: "price-list.txt" };
    const entry = entryOf(
      message({
        body: "Here is the list.",
        direction: "outbound",
        source: "manual",
        captured_by: "human:rep",
        message_files: [sentFile],
      }),
    );
    expect(entry).toMatchObject({
      side: "ours",
      title: "Here is the list.",
      messageFiles: [sentFile],
    });
  });

  it("keeps the placeholder when no file was kept", () => {
    expect(entryOf(message({ body: "[image]" }))?.title).toBe("[image]");
  });
});
