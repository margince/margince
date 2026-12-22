/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { holdExits } from "../../design-system/presence-testing";
import { RecordDetails } from "../../design-system/recorddetails";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { translate } from "../../i18n";
import { en } from "../../i18n/en";
import { view } from "../../testing/contactpage.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../../testing/story-utils";
import { ContactTagsSection, useContactAboutSections } from "./contactdetails";

afterEach(cleanup);

// The verb belongs to the panel, not to each host that mounts it. A contact
// page once shipped with tags a reader could see and no way to add one. The add
// button lived in the company wrapper and the contact mount never placed it.
// These drive the real mount, so they fail if it stops computing `canEdit`
// correctly. A literal prop would only prove the panel obeys whatever it gets.
describe("the contact mount offers the verb the panel draws", () => {
  const CONTACT = "01a06151-0000-7000-8000-000000000002";

  // The tags read the panel waits on. A bare panel with nothing to show and
  // nothing to offer draws no text, so the read is the signal it has settled.
  let tagsRead = false;
  async function settled() {
    await waitFor(() => expect(tagsRead).toBe(true));
    await act(async () => {});
  }

  function mountContact(
    contact: Record<string, unknown>,
    grants: Record<string, string[]> = { contact: ["update"] },
    seat: "full" | "read" = "full",
  ) {
    tagsRead = false;
    installFetchStub({
      "GET /me": meRoute(grants as never, { seat }),
      [`GET /records/contact/${CONTACT}/tags`]: () => {
        tagsRead = true;
        return jsonResponse({ data: [], withheld: false });
      },
    });
    render(
      <StoryProviders>
        <ContactTagsSection contact={{ id: CONTACT, ...contact } as never} />
      </StoryProviders>,
    );
  }

  // The control: without it, a verb that never renders would pass every test
  // below for the wrong reason.
  it("offers the verb on a contact the seat may write", async () => {
    mountContact({ writable: true });
    expect(
      await screen.findByRole("button", { name: en["tags.add"] }),
    ).toBeInTheDocument();
  });

  // The row axis. A rep holding `contact.update` on the OBJECT still may not
  // write a colleague's contact, and the server stamps that as `writable`.
  it("offers no verb on a contact this reader may not write", async () => {
    mountContact({ writable: false });
    await settled();
    expect(screen.queryByRole("button", { name: en["tags.add"] })).toBeNull();
  });

  // The seat axis. A read seat is refused by the licensing middleware before
  // RBAC is consulted. A verb offered to one is a control whose save cannot
  // succeed.
  it("offers no verb to a read seat", async () => {
    mountContact({ writable: true }, { contact: ["update"] }, "read");
    await settled();
    expect(screen.queryByRole("button", { name: en["tags.add"] })).toBeNull();
  });

  // The object axis, for completeness: all three are necessary and none of the
  // others would catch a mount that dropped this one.
  it("offers no verb to a seat holding no update grant", async () => {
    mountContact({ writable: true }, {});
    await settled();
    expect(screen.queryByRole("button", { name: en["tags.add"] })).toBeNull();
  });
});

const HELD = {
  tag_id: "t-1",
  name: "Champion",
  color: "teal",
  archived: false,
  assigned_at: "2026-03-03T10:00:00Z",
};
const EMPLOYER = { company_id: "c-1", company_name: "Brandt Logistics" };

function Column({
  contact,
}: Readonly<{ contact: components["schemas"]["Contact"] }>) {
  const about = useContactAboutSections({ ...view, contact });
  return (
    <>
      <RecordDetails sections={about.sections} />
      {about.element}
    </>
  );
}

type MountOptions = Readonly<{
  contact?: Partial<components["schemas"]["Contact"]>;
  held?: (typeof HELD)[];
  grants?: Parameters<typeof meRoute>[0];
  seat?: "full" | "read";
  tags?: () => Response;
  /** Holds each tag write until it settles. */
  saving?: Promise<void>;
  /** The answer to a tag put on the employer. */
  taggingEmployer?: Promise<Response>;
}>;

function mountColumn({
  contact = {},
  held = [],
  grants = { contact: ["read", "update"], tag: ["read"], company: ["update"] },
  seat = "full",
  tags,
  saving,
  taggingEmployer,
}: MountOptions = {}) {
  let carried = held;
  const reads = { count: 0, next: 0 };
  const applied: unknown[] = [];
  installFetchStub({
    "GET /me": meRoute(grants, { seat }),
    "GET /tags": () =>
      jsonResponse({
        data: [{ id: HELD.tag_id, name: HELD.name, color: HELD.color }],
        page: { has_more: false, next_cursor: null },
      }),
    "GET /records/contact/p-1/tags": () => {
      reads.count += 1;
      return tags?.() ?? jsonResponse({ data: carried, withheld: false });
    },
    "GET /records/contact/p-2/tags": () => {
      reads.next += 1;
      return jsonResponse({ data: [], withheld: false });
    },
    "GET /records/company/c-1/tags": () =>
      jsonResponse({ data: [], withheld: false }),
    "GET /companies/c-1": () =>
      jsonResponse({ id: "c-1", name: EMPLOYER.company_name, writable: true }),
    "POST /tags/t-1/apply": async (body) => {
      applied.push(body);
      const { entity_type } = body as { entity_type: string };
      if (entity_type === "company" && taggingEmployer) return taggingEmployer;
      await saving;
      carried = [HELD];
      return new Response(null, { status: 204 });
    },
    "DELETE /tags/t-1/apply": () => {
      carried = [];
      return jsonResponse({ restore: "r-1" });
    },
  });
  const client = storyQueryClient();
  const page = (shown: MountOptions["contact"]) => (
    <StoryProviders client={client}>
      <ToastProvider>
        <Column
          contact={{ ...view.contact, employer: EMPLOYER, tags: [], ...shown }}
        />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
  const { rerender } = render(page(contact));
  const show = (next: MountOptions["contact"]) => rerender(page(next));
  return { reads, applied, client, show };
}

const changeTags = translate("en", "inlineChoice.change", {
  field: en["tags.panelTitle"],
});
const editMore = translate("en", "record.details.editSection", {
  section: en["record.details.more"],
});

const offerToEmployer = translate("en", "tags.offerCompanyTitle", {
  company: EMPLOYER.company_name,
  tag: HELD.name,
});

type User = ReturnType<typeof userEvent.setup>;

async function openMoreDialog(user: User) {
  await user.click(await screen.findByRole("button", { name: editMore }));
  return screen.getByRole("dialog", { name: en["record.details.more"] });
}

async function openTagsDrawer(user: User) {
  const dialog = await openMoreDialog(user);
  await user.click(within(dialog).getByRole("button", { name: changeTags }));
  return screen.getByRole("dialog", { name: en["tags.panelTitle"] });
}

async function addChampion(user: User, drawer: HTMLElement) {
  await user.click(
    await within(drawer).findByRole("button", { name: en["tags.add"] }),
  );
  await user.click(await screen.findByRole("option", { name: HELD.name }));
}

const unavailable = () =>
  jsonResponse({ title: "Unavailable", status: 503 }, 503);

const tagsDrawer = () =>
  screen.queryByRole("dialog", { name: en["tags.panelTitle"] });

const tagsRow = (dialog: HTMLElement) =>
  within(dialog).getByRole("group", { name: en["tags.panelTitle"] });

const foldedRow = () =>
  document.querySelector<HTMLElement>(".recorddetails-fold");

describe("the tags in the contact's More details dialog", () => {
  it("offers an untagged contact Change Tags last, before any tags read", async () => {
    const user = userEvent.setup();
    const { reads } = mountColumn();
    const dialog = await openMoreDialog(user);
    expect(tagsRow(dialog)).toHaveTextContent(en["field.unset"]);
    const rows = [...dialog.querySelectorAll("label, legend")];
    expect(rows.at(-1)).toHaveTextContent(en["tags.panelTitle"]);
    expect(reads.count).toBe(0);
  });

  it("adds the first tag in the drawer and then shows the Tags row", async () => {
    const user = userEvent.setup();
    const { applied, reads } = mountColumn();
    const drawer = await openTagsDrawer(user);
    await within(drawer).findByRole("button", { name: en["tags.add"] });
    expect(reads.count).toBe(1);

    await addChampion(user, drawer);
    await within(drawer).findByRole("link", { name: HELD.name });
    expect(applied).toEqual([{ entity_type: "contact", entity_id: "p-1" }]);
    await user.keyboard("{Escape}");

    await waitFor(() => expect(foldedRow()).toHaveTextContent(HELD.name));
    expect(tagsRow(await openMoreDialog(user))).toHaveTextContent(HELD.name);
  });

  it("shows a tag that was still saving when the drawer closed", async () => {
    const user = userEvent.setup();
    let land = () => {};
    const saving = new Promise<void>((resolve) => {
      land = resolve;
    });
    const { applied } = mountColumn({ saving });
    const drawer = await openTagsDrawer(user);
    await addChampion(user, drawer);
    await waitFor(() => expect(applied).toHaveLength(1));
    await user.click(
      within(drawer).getByRole("button", { name: en["common.close"] }),
    );
    await waitFor(() => expect(tagsDrawer()).toBeNull());

    land();
    await waitFor(() => expect(foldedRow()).toHaveTextContent(HELD.name));
  });

  it("offers the tag just added in the drawer to the contact's company", async () => {
    const user = userEvent.setup();
    mountColumn();
    const drawer = await openTagsDrawer(user);
    await addChampion(user, drawer);
    expect(
      await within(drawer).findByText(offerToEmployer),
    ).toBeInTheDocument();
  });

  it("reads the tags the contact carries, and none once the last is removed", async () => {
    const user = userEvent.setup();
    mountColumn({
      held: [HELD],
      contact: { tags: [{ tag_id: HELD.tag_id, name: HELD.name }] },
    });
    const dialog = await openMoreDialog(user);
    expect(tagsRow(dialog)).toHaveTextContent(HELD.name);
    await user.click(
      within(dialog).getByRole("button", { name: en["create.cancel"] }),
    );

    await user.click(
      await screen.findByRole("button", {
        name: translate("en", "tags.removeTag", { name: HELD.name }),
      }),
    );
    await waitFor(() => expect(screen.queryByText(HELD.name)).toBeNull());
    expect(tagsRow(await openMoreDialog(user))).toHaveTextContent(
      en["field.unset"],
    );
  });

  it("says the tags are hidden from a reader they are withheld from", async () => {
    const user = userEvent.setup();
    mountColumn({
      grants: { contact: ["read", "update"] },
      tags: () => jsonResponse({ data: [], withheld: true }),
    });
    await waitFor(() =>
      expect(foldedRow()).toHaveTextContent(en["tags.withheld"]),
    );
    const row = tagsRow(await openMoreDialog(user));
    expect(row).toHaveTextContent(en["tags.withheld"]);
    expect(row).not.toHaveTextContent(en["field.unset"]);
  });

  it("says the tags could not be read, and reads them again on Retry", async () => {
    const user = userEvent.setup();
    let failing = true;
    mountColumn({
      tags: () =>
        failing ? unavailable() : jsonResponse({ data: [], withheld: false }),
    });
    const drawer = await openTagsDrawer(user);
    const retry = await within(drawer).findByRole("button", {
      name: en["state.retry"],
    });
    failing = false;
    await user.click(retry);
    expect(
      await within(drawer).findByRole("button", { name: en["tags.add"] }),
    ).toBeInTheDocument();
  });

  it("offers Retry when the tags cannot be read again after an add, then the offer", async () => {
    const user = userEvent.setup();
    let asked = 0;
    mountColumn({
      tags: () => {
        asked += 1;
        if (asked === 2) return unavailable();
        return jsonResponse({
          data: asked === 1 ? [] : [HELD],
          withheld: false,
        });
      },
    });
    const drawer = await openTagsDrawer(user);
    await addChampion(user, drawer);
    await user.click(
      await within(drawer).findByRole("button", { name: en["state.retry"] }),
    );
    expect(
      await within(drawer).findByText(offerToEmployer),
    ).toBeInTheDocument();
  });

  it("names the tags the contact carries when their own read fails", async () => {
    const user = userEvent.setup();
    const { reads } = mountColumn({
      contact: { tags: [{ tag_id: HELD.tag_id, name: HELD.name }] },
      tags: unavailable,
    });
    await waitFor(() => expect(reads.count).toBe(1));
    expect(tagsRow(await openMoreDialog(user))).toHaveTextContent(HELD.name);
  });

  it("asks for no tags of the next contact after the drawer opened on this one", async () => {
    const user = userEvent.setup();
    const { reads, show } = mountColumn();
    await openTagsDrawer(user);
    await waitFor(() => expect(reads.count).toBe(1));
    show({ id: "p-2" });
    await act(async () => {});
    expect(tagsDrawer()).toBeNull();
    expect(reads.next).toBe(0);
  });

  it("leaves the drawer closed once an archived contact is restored", async () => {
    const user = userEvent.setup();
    const { show } = mountColumn();
    await openTagsDrawer(user);
    show({ archived_at: "2026-08-01T00:00:00Z" });
    expect(tagsDrawer()).toBeNull();
    show({ archived_at: null });
    await screen.findByRole("button", { name: editMore });
    expect(tagsDrawer()).toBeNull();
  });

  it.each<[string, MountOptions]>([
    [
      "an archived contact",
      { contact: { archived_at: "2026-08-01T00:00:00Z" } },
    ],
    ["a contact this reader may not write", { contact: { writable: false } }],
    ["a read seat", { seat: "read" }],
    [
      "a seat with no update grant",
      { grants: { contact: ["read"], tag: ["read"] } },
    ],
  ])("offers no Change Tags on %s", async (_, options) => {
    const { client, reads } = mountColumn(options);
    await waitFor(() => expect(client.getQueryData(["me"])).toBeDefined());
    await act(async () => {});
    expect(screen.queryByRole("button", { name: editMore })).toBeNull();
    expect(reads.count).toBe(0);
  });
});

describe("the company offer in the tags drawer, accepted and not yet answered", () => {
  const LOCKED = "This record is locked.";
  const refusal = () =>
    jsonResponse({ title: "Forbidden", detail: LOCKED }, 403);

  async function acceptOffer(user: User) {
    let answer: (response: Response) => void = () => {};
    const taggingEmployer = new Promise<Response>((resolve) => {
      answer = resolve;
    });
    const { applied, show } = mountColumn({ taggingEmployer });
    const drawer = await openTagsDrawer(user);
    await addChampion(user, drawer);
    await user.click(
      await within(drawer).findByRole("button", {
        name: translate("en", "tags.offerCompanyAccept", {
          company: EMPLOYER.company_name,
        }),
      }),
    );
    await waitFor(() =>
      expect(applied).toContainEqual({
        entity_type: "company",
        entity_id: EMPLOYER.company_id,
      }),
    );
    return { drawer, answer, show };
  }

  const close = (user: User, drawer: HTMLElement) =>
    user.click(
      within(drawer).getByRole("button", { name: en["common.close"] }),
    );

  it("says in a toast why it was refused once the drawer has closed", async () => {
    const user = userEvent.setup();
    const { drawer, answer } = await acceptOffer(user);
    await close(user, drawer);
    await waitFor(() => expect(tagsDrawer()).toBeNull());

    answer(refusal());

    expect(await screen.findByRole("status")).toHaveTextContent(LOCKED);
  });

  it("says so in a toast while the drawer is still sliding out", async () => {
    const user = userEvent.setup();
    const { drawer, answer } = await acceptOffer(user);
    const exits = holdExits();
    try {
      await close(user, drawer);
      expect(drawer).toBeInTheDocument();

      answer(refusal());

      expect(await screen.findByRole("status")).toHaveTextContent(LOCKED);
    } finally {
      exits.mockRestore();
    }
  });

  it("shows a refusal in the open drawer, and in no toast", async () => {
    const user = userEvent.setup();
    const { drawer, answer } = await acceptOffer(user);

    answer(refusal());

    expect(await within(drawer).findByRole("alert")).toHaveTextContent(LOCKED);
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("confirms the company was tagged after the drawer has closed", async () => {
    const user = userEvent.setup();
    const { drawer, answer } = await acceptOffer(user);
    await close(user, drawer);
    await waitFor(() => expect(tagsDrawer()).toBeNull());

    answer(new Response(null, { status: 204 }));

    expect(await screen.findByRole("status")).toHaveTextContent(
      translate("en", "tags.offerCompanyDone", {
        tag: HELD.name,
        company: EMPLOYER.company_name,
      }),
    );
  });

  it("names the company it tagged when the contact's company changes first", async () => {
    const user = userEvent.setup();
    const { answer, show } = await acceptOffer(user);
    show({ employer: { company_id: "c-2", company_name: "Nordwind GmbH" } });

    answer(new Response(null, { status: 204 }));

    expect(await screen.findByRole("status")).toHaveTextContent(
      translate("en", "tags.offerCompanyDone", {
        tag: HELD.name,
        company: EMPLOYER.company_name,
      }),
    );
  });
});
