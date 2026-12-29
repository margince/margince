/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useEffect, useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { SettingList } from "../../design-system/settingrow";
import { en as englishCopy } from "../../i18n/en";
import { sessionOptions } from "../../lib/session";
import { SIGN_OFF_QUERY } from "../../lib/signoff";
import { TEXT_LIMITS } from "../../lib/textlimits_gen";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { NameSettingRows, useAccountNames } from "./settings-names";

function Rows() {
  const names = useAccountNames();
  return (
    <SettingList bleed="settings">
      <NameSettingRows names={names} />
    </SettingList>
  );
}

type User = components["schemas"]["User"];

function displayNameIn(body: unknown): string {
  if (
    typeof body === "object" &&
    body !== null &&
    "display_name" in body &&
    typeof body.display_name === "string"
  ) {
    return body.display_name;
  }
  throw new Error("the write carries no display name");
}

function mount(
  answer: () => Response,
  displayName?: string,
  rename?: (user: User, name: string) => Response,
) {
  const sent: unknown[] = [];
  let held: QueryClient | undefined;
  function HoldClient() {
    const client = useQueryClient();
    useEffect(() => {
      held = client;
    }, [client]);
    return null;
  }
  const client = () => {
    if (!held) throw new Error("no query client mounted");
    return held;
  };
  const me = meFixture({});
  if (displayName !== undefined) me.user.display_name = displayName;
  let heldRead:
    | Readonly<{ taken: () => void; released: Promise<void> }>
    | undefined;
  // Holds back the answer of the next session read.
  const holdNextRead = () => {
    const released = Promise.withResolvers<void>();
    const taken = Promise.withResolvers<void>();
    heldRead = { taken: taken.resolve, released: released.promise };
    return { taken: taken.promise, release: released.resolve };
  };
  installFetchStub({
    "GET /me": async () => {
      // Answered with what the server held when the read came in, however late.
      const answer = jsonResponse(structuredClone(me));
      const slow = heldRead;
      heldRead = undefined;
      slow?.taken();
      await slow?.released;
      return answer;
    },
    "PUT /me/display-name": (body) => {
      const name = displayNameIn(body);
      if (rename) return rename(me.user, name);
      me.user.display_name = name;
      return jsonResponse(me.user);
    },
    "PUT /me/greeting-name": (body) => {
      sent.push(body);
      return answer();
    },
  });
  function Visits() {
    const [visit, setVisit] = useState(0);
    return (
      <>
        <button type="button" onClick={() => setVisit(visit + 1)}>
          Reopen page
        </button>
        <SavePageProvider key={visit}>
          <Rows />
          <PageSaveBar />
        </SavePageProvider>
      </>
    );
  }
  render(
    <StoryProviders>
      <HoldClient />
      <Visits />
    </StoryProviders>,
  );
  return { sent, client, holdNextRead };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("offers no save until a name moves", async () => {
  mount(() => jsonResponse({ greeting_name: "Ada" }));
  await screen.findByRole("textbox", {
    name: englishCopy["settings.greetingName"],
  });
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
});

it("keeps an unchanged earlier long name while saving the greeting", async () => {
  const user = userEvent.setup();
  const name = "界".repeat(TEXT_LIMITS.label + 1);
  const { sent } = mount(() => jsonResponse({ greeting_name: "Ada" }), name);
  const greeting = await screen.findByRole("textbox", {
    name: englishCopy["settings.greetingName"],
  });
  await waitFor(() =>
    expect(
      screen.getByRole("textbox", {
        name: englishCopy["settings.displayName"],
      }),
    ).toHaveValue(name),
  );
  await user.type(greeting, "Ada");
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(sent).toEqual([{ greeting_name: "Ada" }]));
});

it("refuses a newly typed name beyond the shared label bound", async () => {
  mount(() => jsonResponse({}));
  const display = await screen.findByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });
  fireEvent.change(display, {
    target: { value: "界".repeat(TEXT_LIMITS.label + 1) },
  });
  expect(screen.getByRole("button", { name: "Save" })).toHaveAttribute(
    "aria-disabled",
    "true",
  );
});

it("writes the greeting name from the page's save bar", async () => {
  const user = userEvent.setup();
  const { sent } = mount(() => jsonResponse({ greeting_name: "Ada" }));
  await user.type(
    await screen.findByRole("textbox", {
      name: englishCopy["settings.greetingName"],
    }),
    "Ada",
  );
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(sent).toEqual([{ greeting_name: "Ada" }]));
});

const REFUSED_GREETING = "Use a shorter name.";

const refuseGreeting = () =>
  new Response(
    JSON.stringify({
      status: 422,
      code: "validation_error",
      details: {
        errors: [
          {
            field: "greeting_name",
            code: "invalid",
            message: REFUSED_GREETING,
          },
        ],
      },
    }),
    {
      status: 422,
      headers: { "content-type": "application/problem+json" },
    },
  );

const bar = () =>
  screen.getByRole("region", { name: englishCopy["saveBar.unsaved"] });

it("says a refusal that names no field on the bar alone, and keeps what was typed", async () => {
  const user = userEvent.setup();
  mount(
    () =>
      new Response(
        JSON.stringify({ status: 503, code: "service_unavailable" }),
        {
          status: 503,
          headers: { "content-type": "application/problem+json" },
        },
      ),
  );
  const field = await screen.findByRole("textbox", {
    name: englishCopy["settings.greetingName"],
  });
  await user.type(field, "Ada");
  await user.click(screen.getByRole("button", { name: "Save" }));

  const alerts = await screen.findAllByRole("alert");
  expect(alerts).toHaveLength(1);
  expect(bar()).toContainElement(alerts[0] ?? null);
  expect(field).toHaveValue("Ada");
  expect(field).not.toHaveAttribute("aria-invalid", "true");
});

it("says a refusal that names a field once, at that field, and keeps the bar short", async () => {
  const user = userEvent.setup();
  mount(refuseGreeting);
  const field = await screen.findByRole("textbox", {
    name: englishCopy["settings.greetingName"],
  });
  await user.type(field, "Ada");
  await user.click(screen.getByRole("button", { name: "Save" }));

  const sentence = await screen.findByText(REFUSED_GREETING);
  expect(field).toHaveAccessibleDescription(
    expect.stringContaining(REFUSED_GREETING),
  );
  expect(bar()).not.toContainElement(sentence);
  expect(within(bar()).getByText(englishCopy["saveBar.invalid"])).toBeVisible();
  expect(
    screen
      .getByRole("textbox", { name: englishCopy["settings.displayName"] })
      .getAttribute("aria-invalid"),
  ).not.toBe("true");
});

it("moves to the first refused field when Enter saves, as the bar's Save does", async () => {
  const user = userEvent.setup();
  mount(refuseGreeting);
  await user.type(
    await screen.findByRole("textbox", {
      name: englishCopy["settings.greetingName"],
    }),
    "Ada",
  );
  const display = screen.getByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });
  await user.type(display, "x{Enter}");

  await screen.findByText(REFUSED_GREETING);
  await waitFor(() =>
    expect(
      screen.getByRole("textbox", {
        name: englishCopy["settings.greetingName"],
      }),
    ).toHaveFocus(),
  );
});

it("shows the server's display name on Discard after only the greeting was refused", async () => {
  const user = userEvent.setup();
  const { client } = mount(refuseGreeting);
  const preview = [SIGN_OFF_QUERY, "user-a", "Body", "Subject"];
  client().setQueryData(preview, { text: "Best regards", kind: "closing" });
  const display = await screen.findByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });
  const greeting = screen.getByRole("textbox", {
    name: englishCopy["settings.greetingName"],
  });
  await waitFor(() => expect(display).not.toHaveValue(""));
  await user.clear(display);
  await user.type(display, "Grace Hopper");
  await user.type(greeting, "Grace");
  await user.click(screen.getByRole("button", { name: "Save" }));

  await screen.findByText(REFUSED_GREETING);
  expect(greeting).toHaveValue("Grace");
  expect(client().getQueryState(preview)?.isInvalidated).toBe(true);
  await user.click(screen.getByRole("button", { name: "Discard" }));
  expect(display).toHaveValue("Grace Hopper");
  expect(greeting).toHaveValue("");
});

it("shows the name the server holds on Discard when the write landed but its answer was lost", async () => {
  const user = userEvent.setup();
  mount(refuseGreeting, "Ada Lovelace", (held, name) => {
    held.display_name = name;
    return jsonResponse({ status: 503, code: "service_unavailable" }, 503);
  });
  const display = await screen.findByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });
  await waitFor(() => expect(display).toHaveValue("Ada Lovelace"));
  await user.type(
    screen.getByRole("textbox", { name: englishCopy["settings.greetingName"] }),
    "Grace",
  );
  await user.clear(display);
  await user.type(display, "Grace Hopper");
  await user.click(screen.getByRole("button", { name: "Save" }));
  await screen.findByRole("alert");
  await user.click(screen.getByRole("button", { name: "Discard" }));

  await waitFor(() => expect(display).toHaveValue("Grace Hopper"));
});

it("keeps the saved name when a session read from before the write answers late", async () => {
  const user = userEvent.setup();
  const { client, holdNextRead } = mount(refuseGreeting, "Ada Lovelace");
  const display = await screen.findByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });
  await waitFor(() => expect(display).toHaveValue("Ada Lovelace"));
  await user.clear(display);
  await user.type(display, "Grace Hopper");
  // Another card's save on the same press reads the session again.
  const slow = holdNextRead();
  void client().invalidateQueries({ queryKey: sessionOptions.queryKey });
  await slow.taken;
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull(),
  );

  slow.release();
  await waitFor(() =>
    expect(client().isFetching({ queryKey: sessionOptions.queryKey })).toBe(0),
  );
  expect(display).toHaveValue("Grace Hopper");
});

// Refuses the first rename and stores every later one.
function refusesOnce() {
  let refused = false;
  return (held: User, name: string) => {
    if (!refused) {
      refused = true;
      return jsonResponse({ status: 503, code: "service_unavailable" }, 503);
    }
    held.display_name = name;
    return jsonResponse(held);
  };
}

it("keeps a name saved after the page was reopened when an earlier read answers late", async () => {
  const user = userEvent.setup();
  const { holdNextRead } = mount(refuseGreeting, "Ada Lovelace", refusesOnce());
  const display = () =>
    screen.getByRole("textbox", { name: englishCopy["settings.displayName"] });
  const save = async () => {
    await user.clear(display());
    await user.type(display(), "Grace Hopper");
    await user.click(screen.getByRole("button", { name: "Save" }));
  };
  await waitFor(() => expect(display()).toHaveValue("Ada Lovelace"));
  const slow = holdNextRead();
  await save();
  await slow.taken;
  await user.click(screen.getByRole("button", { name: "Reopen page" }));
  await save();
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull(),
  );

  slow.release();
  // The keys take longer than the late answer takes to be read.
  await user.type(
    screen.getByRole("textbox", { name: englishCopy["settings.greetingName"] }),
    "Grace",
  );
  expect(display()).toHaveValue("Grace Hopper");
});

it("keeps a retried name when the read after the first refusal answers late", async () => {
  const user = userEvent.setup();
  const { holdNextRead } = mount(refuseGreeting, "Ada Lovelace", refusesOnce());
  const display = await screen.findByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });
  await waitFor(() => expect(display).toHaveValue("Ada Lovelace"));
  await user.clear(display);
  await user.type(display, "Grace Hopper");
  const slow = holdNextRead();
  await user.click(screen.getByRole("button", { name: "Save" }));
  await screen.findByRole("alert");
  await slow.taken;
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull(),
  );

  slow.release();
  // The keys take longer than the late answer takes to be read.
  await user.type(
    screen.getByRole("textbox", { name: englishCopy["settings.greetingName"] }),
    "Grace",
  );
  expect(display).toHaveValue("Grace Hopper");
});

it("takes the read after the last lost answer, though an earlier one answers first", async () => {
  const user = userEvent.setup();
  let saves = 0;
  const { holdNextRead } = mount(
    refuseGreeting,
    "Ada Lovelace",
    (held, name) => {
      saves += 1;
      if (saves === 2) held.display_name = name;
      return jsonResponse({ status: 503, code: "service_unavailable" }, 503);
    },
  );
  const display = await screen.findByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });
  await waitFor(() => expect(display).toHaveValue("Ada Lovelace"));
  await user.clear(display);
  await user.type(display, "Grace Hopper");
  const first = holdNextRead();
  await user.click(screen.getByRole("button", { name: "Save" }));
  await first.taken;
  await screen.findByRole("alert");
  const second = holdNextRead();
  await user.click(screen.getByRole("button", { name: "Save" }));
  await second.taken;

  first.release();
  // The keys take longer than the first answer takes to be read.
  await user.type(
    screen.getByRole("textbox", { name: englishCopy["settings.greetingName"] }),
    "Grace",
  );
  second.release();
  await user.click(screen.getByRole("button", { name: "Discard" }));
  await waitFor(() => expect(display).toHaveValue("Grace Hopper"));
});

it("ignores an answer about another user", async () => {
  const user = userEvent.setup();
  const { client } = mount(refuseGreeting, "Ada Lovelace", (held) =>
    jsonResponse({ ...held, id: "another-user", display_name: "Someone" }),
  );
  const display = await screen.findByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });
  await waitFor(() => expect(display).toHaveValue("Ada Lovelace"));
  await user.type(display, "x");
  await user.click(screen.getByRole("button", { name: "Save" }));

  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull(),
  );
  expect(display).toHaveValue("Ada Lovelace");
  expect(client().getQueryData(sessionOptions.queryKey)?.user.id).toBe(
    meFixture({}).user.id,
  );
});

it("does not save on the Enter that ends an IME composition", async () => {
  const user = userEvent.setup();
  const { sent } = mount(() => jsonResponse({ greeting_name: "Việt" }));
  const field = await screen.findByRole("textbox", {
    name: englishCopy["settings.greetingName"],
  });
  await user.type(field, "Việt");
  fireEvent.keyDown(field, { key: "Enter", isComposing: true });
  fireEvent.keyDown(field, { key: "Enter", keyCode: 229 });
  expect(sent).toHaveLength(0);
  fireEvent.keyDown(field, { key: "Enter" });
  await waitFor(() => expect(sent).toHaveLength(1));
});
