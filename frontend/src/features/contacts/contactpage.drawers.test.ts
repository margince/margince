/** @vitest-environment happy-dom */
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { type Translator, translate } from "../../i18n";
import { currentParams } from "../../lib/urlstate";
import { runContactMomentAction } from "./contactpage.drawers";

afterEach(() => {
  window.location.hash = "";
});

it("opens the exact privacy duty without retaining an unrelated queue filter", () => {
  window.location.hash =
    "#/contacts/p-1?owner=other&filter=tasks&queue_view=decisions";
  const t: Translator = (key, params) => translate("en", key, params);
  runContactMomentAction(
    {
      kind: "open_record",
      label: "Review privacy duty",
      state: "available",
      destination: { surface: "privacy_notice", entity_id: "case-1" },
    },
    t,
    {
      contactId: "p-1",
      openComposer: vi.fn(),
      setDrawer: vi.fn(),
      openBrief: vi.fn(),
      openTasks: vi.fn(),
      openMeetings: vi.fn(),
      nextMeetingId: null,
    },
  );
  const params = currentParams();
  expect(window.location.hash).toContain("#/settings/privacy/duties?");
  expect(params.get("notice_case")).toBe("case-1");
  expect(params.has("queue_scope")).toBe(false);
  expect(params.has("owner")).toBe(false);
  expect(params.has("filter")).toBe(false);
  expect(params.has("queue_view")).toBe(false);
});

it("opens the contact's task list for the line about colleagues' work", () => {
  const openTasks = vi.fn();
  const t: Translator = (key, params) => translate("en", key, params);
  runContactMomentAction(
    {
      kind: "open_record",
      label: "Open the tasks",
      state: "available",
      destination: {
        surface: "task_list",
        entity_type: "contact",
        entity_id: "p-1",
      },
    },
    t,
    {
      contactId: "p-1",
      openComposer: vi.fn(),
      setDrawer: vi.fn(),
      openBrief: vi.fn(),
      openTasks,
      openMeetings: vi.fn(),
      nextMeetingId: null,
    },
  );
  expect(openTasks).toHaveBeenCalledTimes(1);
});

it("opens the contact's meetings for the line about a colleague's meeting", () => {
  const openMeetings = vi.fn();
  const t: Translator = (key, params) => translate("en", key, params);
  runContactMomentAction(
    {
      kind: "open_record",
      label: "Open the meetings",
      state: "available",
      destination: {
        surface: "meeting_list",
        entity_type: "contact",
        entity_id: "p-1",
      },
    },
    t,
    {
      contactId: "p-1",
      openComposer: vi.fn(),
      setDrawer: vi.fn(),
      openBrief: vi.fn(),
      openTasks: vi.fn(),
      openMeetings,
      nextMeetingId: null,
    },
  );
  expect(openMeetings).toHaveBeenCalledTimes(1);
});

describe("a related record opened from a record that came from the Worklist", () => {
  const openDeal: components["schemas"]["ContactMomentAction"] = {
    kind: "open_record",
    label: "Open the deal",
    state: "available",
    destination: { surface: "record", entity_type: "deal", entity_id: "d-1" },
  };
  const handlers = {
    contactId: "c-1",
    openComposer: vi.fn(),
    setDrawer: vi.fn(),
    openBrief: vi.fn(),
    openTasks: vi.fn(),
    openMeetings: vi.fn(),
    nextMeetingId: null,
  };
  const t: Translator = (key, params) => translate("en", key, params);

  it("carries the way back onto the deal a contact moment opens", () => {
    window.location.hash = "#/contacts/c-1?filter=tasks&from=worklist";
    runContactMomentAction(openDeal, t, handlers);

    expect(window.location.hash).toBe("#/deals/d-1?filter=tasks&from=worklist");
  });

  it("opens the composer drafting when the moment names the composer", () => {
    const openComposer = vi.fn();
    runContactMomentAction(
      {
        kind: "draft_reply",
        label: "Draft a follow-up",
        state: "available",
        destination: {
          surface: "composer",
          entity_type: "activity",
          entity_id: "a-1",
          prefill: { intent: "follow_up" },
        },
      },
      t,
      { ...handlers, openComposer },
    );

    expect(openComposer).toHaveBeenCalledWith(
      translate("en", "contact.composer.intentFollowUp"),
      true,
      "a-1",
    );
  });

  it("opens the deal bare when the contact came from anywhere else", () => {
    window.location.hash = "#/contacts/c-1";
    runContactMomentAction(openDeal, t, handlers);

    expect(window.location.hash).toBe("#/deals/d-1");
  });
});
