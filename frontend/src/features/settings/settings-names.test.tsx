/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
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

// An answer held back until the test lets it arrive.
function slowAnswer() {
  const taken = Promise.withResolvers<void>();
  const released = Promise.withResolvers<void>();
  const read = Promise.withResolvers<void>();
  let asked = false;
  return {
    /** Whether the server has the request by now, for one that must be sent. */
    wasAsked: () => asked,
    /** Resolves once the server has the request. */
    taken: taken.promise,
    /** Lets the answer in, and returns once the page has read and applied it. */
    arrive: () =>
      act(async () => {
        released.resolve();
        await read.promise;
      }),
    // `answer` is made on release, so a write in it lands only then.
    hold: async (answer: () => Response) => {
      asked = true;
      taken.resolve();
      await released.promise;
      const response = answer();
      const text = response.text.bind(response);
      response.text = async () => {
        const body = await text();
        read.resolve();
        return body;
      };
      return response;
    },
  };
}

type Answer = Response | Promise<Response>;

const unavailable = () =>
  jsonResponse({ status: 503, code: "service_unavailable" }, 503);

function mount(
  answer: (user: User) => Answer,
  displayName?: string,
  rename?: (user: User, name: string) => Answer,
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
  let heldRead: ReturnType<typeof slowAnswer> | undefined;
  // Holds back the answer of the next session read.
  const holdNextRead = () => {
    heldRead = slowAnswer();
    return heldRead;
  };
  let reads = 0;
  installFetchStub({
    "GET /me": () => {
      reads += 1;
      // Answered with what the server held when the read came in, however late.
      const then = structuredClone(me);
      const slow = heldRead;
      heldRead = undefined;
      return slow ? slow.hold(() => jsonResponse(then)) : jsonResponse(then);
    },
    "PUT /me/display-name": (body) => {
      const name = displayNameIn(body);
      if (rename) return rename(me.user, name);
      me.user.display_name = name;
      return jsonResponse(me.user);
    },
    "PUT /me/greeting-name": (body) => {
      sent.push(body);
      return answer(me.user);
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
  const names = () => {
    const user = client().getQueryData(sessionOptions.queryKey)?.user;
    return [user?.display_name, user?.greeting_name];
  };
  return { sent, client, holdNextRead, names, reads: () => reads };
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
    return unavailable();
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

  await slow.arrive();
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
      return unavailable();
    }
    held.display_name = name;
    return jsonResponse(held);
  };
}

it("keeps a name saved after the page was reopened when an earlier read answers late", async () => {
  const user = userEvent.setup();
  const { holdNextRead, names } = mount(
    refuseGreeting,
    "Ada Lovelace",
    refusesOnce(),
  );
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

  await slow.arrive();
  expect(names()[0]).toBe("Grace Hopper");
  expect(display()).toHaveValue("Grace Hopper");
});

it("keeps a retried name when the read after the first refusal answers late", async () => {
  const user = userEvent.setup();
  const { holdNextRead, names } = mount(
    refuseGreeting,
    "Ada Lovelace",
    refusesOnce(),
  );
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

  await slow.arrive();
  expect(names()[0]).toBe("Grace Hopper");
  expect(display).toHaveValue("Grace Hopper");
});

it("takes the read after the last lost answer, though an earlier one answers first", async () => {
  const user = userEvent.setup();
  let saves = 0;
  const { holdNextRead, names } = mount(
    refuseGreeting,
    "Ada Lovelace",
    (held, name) => {
      saves += 1;
      if (saves === 2) held.display_name = name;
      return unavailable();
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

  await first.arrive();
  await second.arrive();
  expect(names()[0]).toBe("Grace Hopper");
  expect(display).toHaveValue("Grace Hopper");
});

const displayField = () =>
  screen.getByRole("textbox", { name: englishCopy["settings.displayName"] });
const greetingField = () =>
  screen.getByRole("textbox", { name: englishCopy["settings.greetingName"] });

async function saveAs(user: UserEvent, field: HTMLElement, name: string) {
  await user.clear(field);
  await user.type(field, name);
  await user.click(screen.getByRole("button", { name: "Save" }));
}

const reopen = (user: UserEvent) =>
  user.click(screen.getByRole("button", { name: "Reopen page" }));

it("keeps the newer name when an earlier save answers after it", async () => {
  const user = userEvent.setup();
  const first = slowAnswer();
  const { holdNextRead, names } = mount(
    refuseGreeting,
    "Ada Lovelace",
    (held, name) => {
      held.display_name = name;
      const answer = jsonResponse(held);
      return name === "Grace" ? first.hold(() => answer) : answer;
    },
  );
  await waitFor(() => expect(displayField()).toHaveValue("Ada Lovelace"));
  await saveAs(user, displayField(), "Grace");
  await first.taken;
  await reopen(user);
  await saveAs(user, displayField(), "Grace Hopper");
  await waitFor(() => expect(names()[0]).toBe("Grace Hopper"));

  const read = holdNextRead();
  await first.arrive();
  expect(names()[0]).toBe("Grace Hopper");
  expect(read.wasAsked()).toBe(true);
  await read.arrive();
  expect(names()[0]).toBe("Grace Hopper");
});

it.each(["earlier", "later"])(
  "takes the last of two names whose answers were both lost when the %s read answers first",
  async (firstIn) => {
    const user = userEvent.setup();
    const { holdNextRead, names } = mount(
      refuseGreeting,
      "Ada Lovelace",
      (held, name) => {
        held.display_name = name;
        return unavailable();
      },
    );
    await waitFor(() => expect(displayField()).toHaveValue("Ada Lovelace"));
    const first = holdNextRead();
    await saveAs(user, displayField(), "Grace");
    await first.taken;
    await screen.findByRole("alert");
    const second = holdNextRead();
    await saveAs(user, displayField(), "Grace Hopper");
    await second.taken;

    const order = [first, second];
    if (firstIn === "later") order.reverse();
    for (const read of order) await read.arrive();
    expect(names()[0]).toBe("Grace Hopper");
  },
);

it.each(["display name", "greeting name"])(
  "keeps both names when each answer carries the other's old one and the %s answers first",
  async (firstIn) => {
    const user = userEvent.setup();
    const [display, greeting] = [slowAnswer(), slowAnswer()];
    const { names } = mount(
      (held) => {
        const old = { ...held, display_name: "Ada Lovelace" };
        held.greeting_name = "G";
        return greeting.hold(() =>
          jsonResponse({ ...old, greeting_name: "G" }),
        );
      },
      "Ada Lovelace",
      (held, name) => {
        const answer = { ...held, display_name: name };
        held.display_name = name;
        return display.hold(() => jsonResponse(answer));
      },
    );
    await waitFor(() => expect(displayField()).toHaveValue("Ada Lovelace"));
    await saveAs(user, displayField(), "Grace Hopper");
    await display.taken;
    await reopen(user);
    await saveAs(user, greetingField(), "G");
    await greeting.taken;

    const order = [display, greeting];
    if (firstIn === "greeting name") order.reverse();
    for (const answer of order) await answer.arrive();
    expect(names()).toEqual(["Grace Hopper", "G"]);
  },
);

it("reads again when a save lands after a later one was refused", async () => {
  const user = userEvent.setup();
  const first = slowAnswer();
  const { holdNextRead, names } = mount(
    refuseGreeting,
    "Ada Lovelace",
    (held, name) =>
      name === "Grace"
        ? first.hold(() => {
            held.display_name = name;
            return jsonResponse(held);
          })
        : unavailable(),
  );
  await waitFor(() => expect(displayField()).toHaveValue("Ada Lovelace"));
  await saveAs(user, displayField(), "Grace");
  await first.taken;
  await reopen(user);
  const afterRefusal = holdNextRead();
  await saveAs(user, displayField(), "Grace Hopper");
  await afterRefusal.arrive();
  expect(names()[0]).toBe("Ada Lovelace");

  const afterLanding = holdNextRead();
  await first.arrive();
  expect(afterLanding.wasAsked()).toBe(true);
  await afterLanding.arrive();
  expect(names()[0]).toBe("Grace");
});

it("ends a save in its own read when an earlier one landed while it was out", async () => {
  const user = userEvent.setup();
  const [first, second] = [slowAnswer(), slowAnswer()];
  const { holdNextRead, names } = mount(
    refuseGreeting,
    "Ada Lovelace",
    (held, name) =>
      (name === "Grace" ? first : second).hold(() => {
        held.display_name = name;
        return jsonResponse(held);
      }),
  );
  await waitFor(() => expect(displayField()).toHaveValue("Ada Lovelace"));
  await saveAs(user, displayField(), "Grace");
  await first.taken;
  await reopen(user);
  await saveAs(user, displayField(), "Grace Hopper");
  await second.taken;

  const afterFirst = holdNextRead();
  await first.arrive();
  expect(afterFirst.wasAsked()).toBe(true);
  expect(displayField()).toHaveValue("Grace Hopper");
  const afterSecond = holdNextRead();
  await second.arrive();
  expect(afterSecond.wasAsked()).toBe(true);
  await afterSecond.arrive();
  await afterFirst.arrive();
  expect(names()[0]).toBe("Grace Hopper");
});

it("reads again when another answer reached the page during the read after a refusal", async () => {
  const user = userEvent.setup();
  let server: User | undefined;
  const { client, holdNextRead, names } = mount(
    refuseGreeting,
    "Ada Lovelace",
    (held) => {
      server = held;
      return unavailable();
    },
  );
  await waitFor(() => expect(displayField()).toHaveValue("Ada Lovelace"));
  const early = holdNextRead();
  await saveAs(user, displayField(), "Grace Hopper");
  await early.taken;

  // Renamed in another tab, and this one refetches on focus.
  if (!server) throw new Error("the save never reached the server");
  server.display_name = "Ada King";
  await act(() =>
    client().refetchQueries({ queryKey: sessionOptions.queryKey }),
  );
  expect(names()[0]).toBe("Ada King");

  const again = holdNextRead();
  await early.arrive();
  expect(names()[0]).toBe("Ada King");
  expect(again.wasAsked()).toBe(true);
  await again.arrive();
  expect(names()[0]).toBe("Ada King");
});

it("reads again when another answer reached the page while a save was out", async () => {
  const user = userEvent.setup();
  const slow = slowAnswer();
  let server: User | undefined;
  const { client, holdNextRead, names } = mount(
    refuseGreeting,
    "Ada Lovelace",
    (held, name) => {
      server = held;
      held.display_name = name;
      const answer = jsonResponse(held);
      return slow.hold(() => answer);
    },
  );
  await waitFor(() => expect(displayField()).toHaveValue("Ada Lovelace"));
  await saveAs(user, displayField(), "Grace Hopper");
  await slow.taken;

  // Renamed in another tab after the save landed, and this one refetches.
  if (!server) throw new Error("the save never reached the server");
  server.display_name = "Ada King";
  await act(() =>
    client().refetchQueries({ queryKey: sessionOptions.queryKey }),
  );
  const again = holdNextRead();
  await slow.arrive();
  expect(again.wasAsked()).toBe(true);
  await again.arrive();
  expect(names()[0]).toBe("Ada King");
  await waitFor(() => expect(displayField()).toHaveValue("Ada King"));
});

it.each([
  { saved: "one name", greeting: "" },
  { saved: "both names", greeting: "Grace" },
])(
  "reads the session no more often for saving $saved",
  async ({ greeting }) => {
    const user = userEvent.setup();
    const { names, reads } = mount((held) => {
      held.greeting_name = greeting;
      return jsonResponse(held);
    }, "Ada Lovelace");
    await waitFor(() => expect(displayField()).toHaveValue("Ada Lovelace"));
    const before = reads();
    if (greeting) await user.type(greetingField(), greeting);
    await saveAs(user, displayField(), "Grace Hopper");
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: "Save" })).toBeNull(),
    );
    expect(names()).toEqual(["Grace Hopper", greeting || undefined]);
    expect(reads()).toBe(before);
  },
);

it("asks again for what a name is shown in when a refused save may have landed", async () => {
  const user = userEvent.setup();
  const { client, holdNextRead } = mount(
    refuseGreeting,
    "Ada Lovelace",
    (held, name) => {
      held.display_name = name;
      return unavailable();
    },
  );
  const shownIn = [[SIGN_OFF_QUERY, "user-a"], ["scheduling-profile"]];
  for (const key of shownIn) client().setQueryData(key, {});
  await waitFor(() => expect(displayField()).toHaveValue("Ada Lovelace"));
  const read = holdNextRead();
  await saveAs(user, displayField(), "Grace Hopper");
  await read.taken;
  await read.arrive();
  for (const key of shownIn) {
    expect(client().getQueryState(key)?.isInvalidated).toBe(true);
  }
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
