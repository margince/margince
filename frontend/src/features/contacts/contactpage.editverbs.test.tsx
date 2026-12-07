/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import {
  mount,
  openRecordMenu,
  pressRecordVerb,
  view,
} from "../../testing/contactpage.testkit";
import { steppedClock } from "../../testing/steppedclock";
import { jsonResponse } from "../../testing/story-utils";

// The verb shows "Meet", so its name starts with the word a speech user says.
const MEET_NAME = `${en["record.verb.meet"]}, ${en["contact.action.meetings"]}`;

// The header's edit/merge/archive verbs, restored to the record page every
// contact actually opens to — now rows of its overflow menu rather than
// buttons in the open. Its own file, sharing contactpage.testkit.tsx's fixture
// and menu opener with contactpage.test.tsx rather than duplicating them.

type Contact360 = components["schemas"]["Contact360"];

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("a live contact that is not the viewer's to change refuses its core write verbs", () => {
  const sentence =
    "You cannot edit this contact. Ask the owner to hand it over or share it, or ask an administrator.";
  const notMine: Contact360 = {
    ...view,
    contact: { ...view.contact, owner_id: "u-other", writable: false },
  };

  it("refuses edit, merge and archive from the same sentence", async () => {
    mount("overview", notMine);

    await screen.findByText(sentence);
    // Refused, not withdrawn: the rows are there to be read and say why they
    // will not press.
    await openRecordMenu();
    for (const testId of ["merge-record", "archive-record"]) {
      const verb = await screen.findByTestId(testId);
      expect(verb.hasAttribute("disabled")).toBe(true);
      expect(
        document.getElementById(verb.getAttribute("aria-describedby") ?? "")
          ?.textContent,
      ).toBe(sentence);
    }
  });
});

describe("a reader the server does not let archive this contact", () => {
  it("shows archive disabled with the reason and no dialog opens", async () => {
    // A rep who does not own the contact: update, no delete, and the server's
    // per-row answer says no.
    const notTheirs: Contact360 = {
      ...view,
      contact: { ...view.contact, archivable: false },
    };
    mount("overview", notTheirs, [], {}, { contact: ["read", "update"] });
    await openRecordMenu();
    const verb = await screen.findByTestId("archive-record");
    await waitFor(() => expect(verb.hasAttribute("disabled")).toBe(true));
    expect(
      document.getElementById(verb.getAttribute("aria-describedby") ?? "")
        ?.textContent,
    ).toBe(en["record.archiveRefused"]);
  });
});

describe("a reader whose role only reads", () => {
  it("names the role, not the owner, on the page and on archive", async () => {
    const readOnly: Contact360 = {
      ...view,
      contact: { ...view.contact, archivable: false, writable: false },
    };
    mount("overview", readOnly, [], {}, { contact: ["read"] });

    await screen.findAllByText(en["record.roleReadsOnly"]);
    expect(screen.queryByText(en["contact.notYoursToChange"])).toBeNull();
    await openRecordMenu();
    const verb = await screen.findByTestId("archive-record");
    await waitFor(() =>
      expect(
        document.getElementById(verb.getAttribute("aria-describedby") ?? "")
          ?.textContent,
      ).toBe(en["record.roleReadsOnly"]),
    );
  });
});

describe("the header's core record verbs — edit, merge, archive", () => {
  it("PATCHes /contacts/{id} from the header's edit form, and the page shows the save — not the stale 360 it had cached", async () => {
    let patchBody: unknown = null;
    let saved = false;
    // version is the field EditAction's own record.version reads, and its
    // absence throws inside the update callback (requireVersion) rather than
    // sending nothing — the shared fixture carries no version because no
    // other spec that imports it writes the record.
    const withVersion: Contact360 = {
      ...view,
      contact: { ...view.contact, version: 3, title: "Old title" },
    };
    mount("research", withVersion, [], {
      "PATCH /contacts/p-1": (body) => {
        patchBody = body;
        saved = true;
        return jsonResponse({ ...withVersion.contact, title: "New title" });
      },
      // The page reads the contact through /360, not through the edit
      // response — a save that invalidates the wrong cache key answers the
      // PATCH correctly and still shows the header title it had before.
      "GET /contacts/p-1/360": () =>
        jsonResponse(
          saved
            ? {
                ...withVersion,
                contact: { ...withVersion.contact, title: "New title" },
              }
            : withVersion,
        ),
    });

    const subtitle = () =>
      document.querySelector(".record-split-lines")?.textContent ?? "";
    await waitFor(() => expect(subtitle()).toContain("Old title"));
    await userEvent.click(
      await screen.findByRole("button", { name: /^Change Job title/ }),
    );
    const title = await screen.findByRole("textbox", { name: "Job title" });
    await userEvent.clear(title);
    await userEvent.type(title, "New title{Enter}");

    await waitFor(() => expect(patchBody).toBeTruthy());
    expect(patchBody).toMatchObject({ title: "New title" });
    await waitFor(() => expect(subtitle()).toContain("New title"));
  });

  it("archives the record from the header", async () => {
    let archived = false;
    mount("overview", view, [], {
      "DELETE /contacts/p-1": () => {
        archived = true;
        return jsonResponse({
          ...view.contact,
          archived_at: "2026-08-14T00:00:00Z",
        });
      },
    });

    await pressRecordVerb("archive-record");
    await userEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: /^Archive/,
      }),
    );

    await waitFor(() => expect(archived).toBe(true));
  });

  // The server refuses both reads for an archived row, and the page still
  // holds the live row in the beat after the archive answers.
  it("asks for no 360 or lists of the contact it just archived", async () => {
    let archived = false;
    let rowReadsAfter = 0;
    const refusedReads: string[] = [];
    const archivedRow = {
      ...view.contact,
      archived_at: "2026-08-14T00:00:00Z",
    };
    mount("overview", view, [], {
      "GET /contacts/p-1": () => {
        if (!archived) return jsonResponse(view.contact);
        rowReadsAfter += 1;
        return jsonResponse(archivedRow);
      },
      "GET /contacts/p-1/360": () => {
        if (archived) refusedReads.push("360");
        return jsonResponse(view);
      },
      "GET /records/contact/p-1/lists": () => {
        if (archived) refusedReads.push("lists");
        return jsonResponse({ data: [], page: { has_more: false } });
      },
      "DELETE /contacts/p-1": () => {
        archived = true;
        return jsonResponse(archivedRow);
      },
    });

    await pressRecordVerb("archive-record");
    await userEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: /^Archive/,
      }),
    );

    await waitFor(() => expect(rowReadsAfter).toBeGreaterThan(0));
    expect(await screen.findByText(en["record.archived"])).toBeTruthy();
    expect(refusedReads).toEqual([]);
  });

  it("says so when the Undo of an archive finds no archive to put back", async () => {
    mount(
      "overview",
      view,
      [],
      {
        "DELETE /contacts/p-1": () =>
          jsonResponse({
            ...view.contact,
            archived_at: "2026-08-14T00:00:00Z",
          }),
        "GET /records/contact/p-1/history": () =>
          jsonResponse({ data: [], page: { has_more: false } }),
      },
      undefined,
      (page) => (
        <ToastProvider>
          {page}
          <ToastRegion />
        </ToastProvider>
      ),
    );

    await pressRecordVerb("archive-record");
    const dialog = await screen.findByRole("dialog");
    // The confirmation and its Undo leave on a timer, so from the archive on
    // the clock is the test's. The page has loaded by now on the real one.
    const user = steppedClock();
    await user.click(within(dialog).getByRole("button", { name: /^Archive/ }));
    await user.click(
      await screen.findByRole("button", { name: en["common.undo"] }),
    );

    expect(
      await screen.findByText(en["contact.undoArchiveNothing"]),
    ).toBeTruthy();
  });

  it("offers merge from the header", async () => {
    mount("overview");

    // Reachability only — MergeAction's own search/confirm flow is exercised
    // fully in contacts.test.tsx, against the identical shared component.
    await openRecordMenu();
    expect(
      (await screen.findByTestId("merge-record")).hasAttribute("disabled"),
    ).toBe(false);
  });
});

// The header's action row, found through the menu that sits in it rather than
// by a class the test spells for itself.
async function headerActions(): Promise<HTMLElement> {
  const trigger = await screen.findByRole("button", {
    name: en["record.moreActions"],
  });
  const row = trigger.closest(".record-split-verbs");
  if (!(row instanceof HTMLElement)) {
    throw new Error("the header's menu does not sit in an action row");
  }
  return row;
}

// The panel the menu's own `aria-controls` names — the same element a screen
// reader is sent to, so a row drawn anywhere else is not in the menu.
async function menuPanel(): Promise<HTMLElement> {
  const trigger = await screen.findByRole("button", {
    name: en["record.moreActions"],
  });
  await userEvent.click(trigger);
  const panel = document.getElementById(
    trigger.getAttribute("aria-controls") ?? "",
  );
  if (!panel) {
    throw new Error("the menu names no panel through aria-controls");
  }
  return panel;
}

describe("every secondary verb is a row of the header's one menu", () => {
  // In the order a reader meets them: Add task, the most frequent, then the
  // record's own writes, the quieter doors, and the destructive one last.
  const ROWS = [
    en["contact.action.addTask"],
    en["merge.contact"],
    en["scheduling.new"],
    en["record.share"],
    en["record.copyLink"],
    en["record.fullHistory"],
    en["contact.action.research"],
    en["record.archive"],
  ];

  it("draws them inside the panel, in order, worded and with no glyph", async () => {
    mount("overview");

    const panel = await menuPanel();
    const rows = await within(panel).findAllByRole("button");
    expect(rows.map((row) => row.textContent)).toEqual(ROWS);
    // A list of named actions with one picture in it is a list with one row
    // the reader has to decode.
    expect(panel.querySelector("svg")).toBeNull();
  });

  it("leaves none of them in the open, and keeps the daily verbs there", async () => {
    mount("overview");

    const actions = await headerActions();
    for (const row of ROWS) {
      expect(within(actions).queryByRole("button", { name: row })).toBeNull();
    }
    // The other direction: the verbs a reader came to do must not cost them
    // an opening press.
    for (const daily of [en["log.title"], MEET_NAME]) {
      expect(within(actions).getByRole("button", { name: daily })).toBeTruthy();
    }
  });
});

describe("the left column edits a contact's fields", () => {
  const withVersion: Contact360 = {
    ...view,
    contact: { ...view.contact, version: 3, title: "Old title" },
  };
  const column = async () =>
    within(
      await waitFor(() => {
        const details = document.querySelector<HTMLElement>(
          ".record-split-details",
        );
        if (!details) throw new Error("the page drew no left column");
        return details;
      }),
    );

  it("saves a title changed in the About section's dialog as a PATCH of that field alone", async () => {
    let patchBody: unknown = null;
    mount("overview", withVersion, [], {
      "PATCH /contacts/p-1": (body) => {
        patchBody = body;
        return jsonResponse({ ...withVersion.contact, title: "New title" });
      },
      "GET /contacts/p-1": () => jsonResponse(withVersion.contact),
    });

    const left = await column();
    await userEvent.click(
      await left.findByRole("button", { name: "Edit About" }),
    );
    const about = within(await screen.findByRole("dialog", { name: "About" }));
    const title = about.getByRole("textbox", { name: "Job title" });
    await userEvent.clear(title);
    await userEvent.type(title, "New title");
    await userEvent.click(about.getByRole("button", { name: "Save" }));

    await waitFor(() => expect(patchBody).toEqual({ title: "New title" }));
  });

  it("offers no change to a contact the reader may not write", async () => {
    mount("overview", {
      ...withVersion,
      contact: { ...withVersion.contact, owner_id: "u-other", writable: false },
    });

    const left = await column();
    await left.findAllByText("Old title");
    expect(left.queryByRole("button", { name: /^Edit / })).toBeNull();
  });
});
