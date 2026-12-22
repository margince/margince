import { describe, expect, it } from "vitest";
import {
  drawsUnread,
  noticeFamily,
  noticeKindLabel,
  noticeReportsFailure,
} from "./noticekind";

describe("noticeFamily", () => {
  it("tells a stage move from any other automation by its origin", () => {
    expect(
      noticeFamily("automation", {
        stage_change: { from_name: "Proposal", to_name: "Won" },
      }),
    ).toBe("stageMove");
    expect(noticeFamily("automation")).toBe("automation");
  });

  it("reads a kind it has never seen as a system notice", () => {
    expect(noticeFamily("a_kind_raised_next_year")).toBe("system");
  });

  it("groups the kinds of one flow under one family", () => {
    expect(noticeFamily("coach_nudge")).toBe("nudge");
    expect(noticeFamily("ownership_request_made")).toBe("access");
    expect(noticeFamily("edit_access_granted")).toBe("access");
    expect(noticeFamily("mail_share_shared")).toBe("access");
    expect(noticeFamily("booking_moved")).toBe("booking");
  });
});

describe("noticeKindLabel", () => {
  it("names a notice by its family", () => {
    expect(noticeKindLabel("approval_pending")).toBe(
      "notifications.kind.approval",
    );
    expect(noticeKindLabel("lead_sla")).toBe("notifications.kind.leadDeadline");
  });
});

describe("noticeReportsFailure", () => {
  it("marks the kinds that say something broke, and no other", () => {
    expect(noticeReportsFailure("data_task_failed")).toBe(true);
    expect(noticeReportsFailure("vcard_staging_failed")).toBe(true);
    expect(noticeReportsFailure("lead_sla")).toBe(false);
  });
});

describe("drawsUnread", () => {
  it("draws the mark only for a notice the badge counts", () => {
    expect(drawsUnread({ counted: true })).toBe(true);
    expect(drawsUnread({ counted: false })).toBe(false);
  });
});
