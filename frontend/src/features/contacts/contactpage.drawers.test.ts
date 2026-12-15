/** @vitest-environment happy-dom */
import { afterEach, expect, it, vi } from "vitest";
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
