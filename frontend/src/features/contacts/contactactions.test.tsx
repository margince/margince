// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import {
  cleanup,
  render,
  renderHook,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { armHoverIntent } from "../../design-system/hoverintent-testing";
import { en } from "../../i18n/en";
import { useShortcutDispatcher } from "../../lib/shortcuts";
import { view } from "../../testing/contactpage.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactActions, useWriteRefusal } from "./contactactions";

// The verb shows "Meet", so its name starts with the word a speech user says.
const MEET_NAME = `${en["record.verb.meet"]}, ${en["scheduling.bookContact"]}`;

const AT = "2026-08-20T10:00:00Z";

afterEach(cleanup);

// Reachable both ways, so a header that drew a Call verb would show it.
const reachable: components["schemas"]["Contact360"] = {
  ...view,
  contact: {
    ...view.contact,
    phones: [
      {
        id: "ph-0",
        phone: "+49 30 1111 2222",
        phone_type: "work",
        is_primary: true,
        position: 0,
        source: "manual",
        captured_by: "human:u-1",
      },
    ],
  },
};

type Verbs = Readonly<{
  onWrite: () => void;
  onLogActivity: () => void;
  onAddTask: () => void;
}>;

const noVerbs: Verbs = {
  onWrite: () => undefined,
  onLogActivity: () => undefined,
  onAddTask: () => undefined,
};

function mountHeader(
  contact = reachable.contact,
  verbs = noVerbs,
  writeRefusalId?: string,
  grants: Parameters<typeof meRoute>[0] = {
    contact: ["read", "update"],
    activity: ["create"],
  },
) {
  installFetchStub({
    "GET /me": meRoute(grants, { seat: "full" }),
    "GET /channel-providers": () => jsonResponse({ data: [] }),
  });
  render(
    <StoryProviders>
      <ContactActions
        view={{ ...reachable, contact }}
        contactId={reachable.contact.id}
        onResearch={() => undefined}
        writeRefusalId={writeRefusalId}
        {...verbs}
      />
      {writeRefusalId && (
        <p id={writeRefusalId}>{en["contact.action.noTransport"]}</p>
      )}
    </StoryProviders>,
  );
}

describe("the contact header", () => {
  it("leads with Email and leaves dialling to the number", () => {
    mountHeader();
    expect(
      screen.getByRole("button", { name: en["contact.action.email"] }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("link", { name: en["contact.action.call"] }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["contact.action.call"] }),
    ).toBeNull();
  });

  it("keeps Meet, Log activity and the menu, with Add task inside it", () => {
    mountHeader();
    expect(
      screen.queryByRole("button", { name: en["log.addTask"] }),
    ).toBeNull();
    for (const verb of [MEET_NAME, en["log.title"], en["record.moreActions"]]) {
      expect(screen.getByRole("button", { name: verb })).toBeTruthy();
    }
  });
});

it.each([false, undefined])(
  "leaves booking and logging out without an attach right: %s",
  async (attachable) => {
    const user = userEvent.setup();
    mountHeader({ ...reachable.contact, attachable });
    expect(screen.queryByRole("button", { name: en["log.title"] })).toBeNull();
    expect(screen.queryByRole("button", { name: MEET_NAME })).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["contact.action.email"] }),
    ).toBeNull();
    await user.click(
      screen.getByRole("button", { name: en["record.moreActions"] }),
    );
    expect(
      screen.queryByRole("button", { name: en["log.addTask"] }),
    ).toBeNull();
    expect(screen.queryByText(en["contact.attachRefused"])).toBeNull();
  },
);

it("allows attaching to a readable contact even when its row cannot be edited", async () => {
  mountHeader({ ...reachable.contact, writable: false, attachable: true });
  await waitFor(() =>
    expect(
      screen.getByRole("button", { name: en["log.title"] }),
    ).toHaveProperty("disabled", false),
  );
  expect(screen.getByRole("button", { name: MEET_NAME })).toHaveProperty(
    "disabled",
    false,
  );
});

// Importing writes activities, so it stands with the verbs that log one.
it.each([
  { held: ["read"], offered: false },
  { held: ["create", "update", "read"], offered: true },
] as const)(
  "offers Import activities to a reader who may import: $offered",
  async ({ held, offered }) => {
    const user = userEvent.setup();
    mountHeader(undefined, undefined, undefined, {
      contact: ["read"],
      activity: ["create"],
      import_run: [...held],
    });
    await user.click(
      screen.getByRole("button", { name: en["record.moreActions"] }),
    );
    await screen.findByText(en["record.fullHistory"]);
    await waitFor(() =>
      expect(
        screen.queryAllByText(en["contact.action.importActivities"]),
      ).toHaveLength(offered ? 1 : 0),
    );
  },
);

describe("the record keys", () => {
  const spies = () => ({
    onWrite: vi.fn(),
    onLogActivity: vi.fn(),
    onAddTask: vi.fn(),
  });

  it("run the verbs the header's own buttons run", async () => {
    const user = userEvent.setup();
    renderHook(() => useShortcutDispatcher());
    const verbs = spies();
    mountHeader(reachable.contact, verbs);
    const log = screen.getByRole("button", { name: en["log.title"] });
    await waitFor(() => expect(log).toHaveProperty("disabled", false));
    expect(log.getAttribute("aria-keyshortcuts")).toBe("n");
    expect(
      screen
        .getByRole("button", { name: en["contact.action.email"] })
        .getAttribute("aria-keyshortcuts"),
    ).toBe("m");

    await user.keyboard("n");
    expect(verbs.onLogActivity).toHaveBeenCalledOnce();
    await user.keyboard("t");
    expect(verbs.onAddTask).toHaveBeenCalledOnce();
    await user.keyboard("m");
    expect(verbs.onWrite).toHaveBeenCalledOnce();
  });

  it("do nothing on a contact the seat may not log against", async () => {
    const user = userEvent.setup();
    renderHook(() => useShortcutDispatcher());
    const verbs = spies();
    mountHeader({ ...reachable.contact, attachable: false }, verbs);
    expect(screen.queryByRole("button", { name: en["log.title"] })).toBeNull();

    await user.keyboard("ntm");
    expect(verbs.onLogActivity).not.toHaveBeenCalled();
    expect(verbs.onAddTask).not.toHaveBeenCalled();
    expect(verbs.onWrite).not.toHaveBeenCalled();
  });

  it("leave M alone on a contact with nowhere to write to", async () => {
    const user = userEvent.setup();
    renderHook(() => useShortcutDispatcher());
    const verbs = spies();
    mountHeader({ ...reachable.contact, primary_email: null }, verbs);
    const log = screen.getByRole("button", { name: en["log.title"] });
    await waitFor(() => expect(log).toHaveProperty("disabled", false));

    await user.keyboard("mn");
    expect(verbs.onWrite).not.toHaveBeenCalled();
    expect(verbs.onLogActivity).toHaveBeenCalledOnce();
  });
});

describe("a refused verb on a contact with nowhere to write to", () => {
  const WHY = en["contact.action.noTransport"];
  const noAddress = { ...reachable.contact, emails: [], primary_email: null };

  it("says why on hover and is described once, by the page's sentence", async () => {
    const user = userEvent.setup();
    armHoverIntent();
    mountHeader(noAddress, noVerbs, "write-refused");
    const write = screen.getByRole("button", {
      name: en["contact.action.write"],
    });
    expect(write.getAttribute("aria-disabled")).toBe("true");
    expect(write.getAttribute("aria-describedby")).toBe("write-refused");
    expect(screen.getAllByText(WHY)).toHaveLength(1);

    const host = write.closest(".icon-action");
    if (!(host instanceof HTMLElement)) {
      throw new Error("the Email verb lost its tooltip host");
    }
    await user.hover(host);
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      `${en["contact.action.write"]}. ${WHY}`,
    );
    expect(write.getAttribute("aria-describedby")).toBe("write-refused");
  });
});

// The thread is there, only not this reader's. So the reason names the chat
// instead of saying there is no thread.
describe("a contact reachable only on a chat the reader may not read", () => {
  const unreadChat: components["schemas"]["Contact360"] = {
    ...reachable,
    contact: {
      ...reachable.contact,
      emails: [],
      primary_email: null,
      reachability: [{ provider: "zalo_oa", reachable: true, since: AT }],
    },
    activities: {
      data: [
        {
          id: "zalo-1",
          kind: "message",
          channel_provider: "zalo_oa",
          content_state: "withheld",
          occurred_at: AT,
          occurred_precision: "instant",
          offers_email: false,
          is_done: true,
          source: "zalo_oa",
          captured_by: "system:capture",
          created_at: AT,
          updated_at: AT,
        },
      ],
      page: { has_more: false },
    },
  };

  it("says the chat is not shared instead of that there is no thread", () => {
    const { result } = renderHook(() => useWriteRefusal(unreadChat), {
      wrapper: StoryProviders,
    });
    expect(result.current).toBe(en["contact.action.noReadableChat"]);
  });

  it("keeps the old reason when there is no chat at all", () => {
    const nothing = {
      ...unreadChat,
      activities: { data: [], page: { has_more: false } },
    };
    const { result } = renderHook(() => useWriteRefusal(nothing), {
      wrapper: StoryProviders,
    });
    expect(result.current).toBe(en["contact.action.noTransport"]);
  });
});
