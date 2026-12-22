import { describe, expect, it } from "vitest";
import { routeHash } from "../lib/router";
import { settingsHref } from "../lib/settingsrouting";
import { noticeAction, noticeKindAction } from "./noticeaction";

describe("manual privacy review destinations", () => {
  it("opens the retained uploaded file through the authorized download endpoint", () => {
    expect(
      noticeAction({ type: "knowledge_document", id: "retained-file" }),
    ).toEqual({
      href: "/v1/knowledge/documents/retained-file",
      label: "corpusAsk.openFile",
    });
  });
  it("opens the recipient's own signature settings", () => {
    expect(noticeAction({ type: "email_signature", id: "signature" })).toEqual({
      href: routeHash(settingsHref("account")),
      label: "settings.signatureEdit",
    });
  });
  it("keeps description review on the matching record", () => {
    expect(noticeAction({ type: "company", id: "company-id" })?.href).toContain(
      "company-id",
    );
  });
  it.each([
    ["legal_entity", "entities"],
    ["signature_template", "email"],
  ])("opens %s reviews on its Company settings tab", (type, tab) => {
    expect(noticeAction({ type, id: "retained-template" })?.href).toBe(
      routeHash(settingsHref("company", tab)),
    );
  });
});

it("opens a retained-review notice at its signature instead of the reader's own settings", () => {
  const action = noticeAction({
    type: "retained_email_signature",
    id: "retained-signature",
  });
  expect(action?.href).toContain("signature_review=retained-signature");
  expect(action?.href).toContain("privacy");
  expect(action?.href).not.toContain("account");
});

it("opens an approval-history review on the audit log narrowed to that approval", () => {
  const action = noticeAction({ type: "approval_history", id: "approval-id" });
  expect(action?.href).toContain("settings/audit");
  expect(action?.href).toContain("entity_type=approval");
  expect(action?.href).toContain("entity_id=approval-id");
});

describe("a notice about a unit's own record", () => {
  const target = { type: "ext:rooms:room", id: "room-id" };

  it("opens the unit's screen at the view the kind declared", () => {
    const action = noticeAction(target, [
      { name: "ext:rooms:room", view: "room-page" },
    ]);
    expect(action?.href).toContain("#/ext/rooms/room-page?");
    expect(action?.href).toContain("record_id=room-id");
    expect(action?.label).toBe("notifications.action.openExtensionRecord");
  });

  it("opens the unit's screen when the directory has not named a view", () => {
    expect(noticeAction(target)?.href).toMatch(/^#\/ext\/rooms\?/);
  });
});

describe("notices about no record", () => {
  it("sends a colleague named on a booking link to Settings, Meetings", () => {
    expect(noticeKindAction("meeting_team_request")).toEqual({
      href: routeHash(settingsHref("meetings")),
      label: "scheduling.settings",
    });
  });
  it("sends the owner of unchecked conversations to the held mail list", () => {
    const action = noticeKindAction("capture_threads_unchecked");
    expect(action?.label).toBe("heldThreads.title");
    expect(action?.href).toContain("review=held");
  });
  it("offers nothing for a kind with no screen to answer it", () => {
    expect(noticeKindAction("capture_backlog_stalled")).toBeUndefined();
  });
});

describe("guest booking changes", () => {
  it.each(["booking_made", "booking_moved", "booking_canceled"])(
    "opens the private meeting for %s",
    (kind) => {
      expect(
        noticeKindAction(kind, { type: "activity", id: "meeting-id" }),
      ).toEqual({
        href: "#/book/meeting-meeting-id",
        label: "standing.exchange.view.meeting",
      });
      expect(noticeKindAction(kind)).toBeUndefined();
      expect(
        noticeKindAction(kind, { type: "lead", id: "lead-id" }),
      ).toBeUndefined();
    },
  );
});
