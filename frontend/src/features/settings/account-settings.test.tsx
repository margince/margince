/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, render, screen, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { pickOption } from "../../design-system/select-testing";
import { en as englishCopy } from "../../i18n/en";
import {
  setSingleKeyShortcutsOn,
  singleKeyShortcutsOn,
} from "../../lib/shortcuts";
import { setThemeChoice, useThemeChoice } from "../../lib/theme";
import { SIGNATURE_ROUTES } from "../../testing/emailsignature.fixtures";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { AccountSettings } from "./account-settings";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  act(() => setSingleKeyShortcutsOn(true));
  act(() => setThemeChoice("system"));
});

function serve(routes: RouteMap) {
  installFetchStub({
    "GET /me/sessions": () => jsonResponse({ sessions: [] }),
    ...SIGNATURE_ROUTES,
    ...routes,
  });
}

it("says so on the save bar and under the field when the account refuses the new language", async () => {
  const user = userEvent.setup();
  serve({
    "GET /me": () => jsonResponse(meFixture({})),
    "PUT /me/locale": () =>
      new Response(
        JSON.stringify({
          status: 503,
          code: "service_unavailable",
          detail: "The language could not be saved.",
        }),
        {
          status: 503,
          headers: { "content-type": "application/problem+json" },
        },
      ),
  });
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
        <PageSaveBar />
      </SavePageProvider>
    </StoryProviders>,
  );
  const language = await screen.findByRole("combobox", { name: "Language" });
  await pickOption(user, language, "Deutsch");
  expect(language).toHaveTextContent("Deutsch");
  await user.click(await screen.findByRole("button", { name: "Save" }));
  const alerts = await screen.findAllByRole("alert");
  for (const alert of alerts) {
    expect(alert).toHaveTextContent("The language could not be saved.");
  }
  const bar = screen.getByRole("region", {
    name: englishCopy["saveBar.unsaved"],
  });
  expect(within(bar).getByRole("alert")).toHaveTextContent(
    "The language could not be saved.",
  );
  // The field names its own refusal beside the bar's summary.
  const named = (language.getAttribute("aria-describedby") ?? "").split(" ");
  expect(alerts.some((alert) => named.includes(alert.id))).toBe(true);
});

it("says an agent set the time zone while the zone is the agent's", async () => {
  const seat = meFixture({});
  serve({
    "GET /me": () =>
      jsonResponse({
        ...seat,
        user: {
          ...seat.user,
          timezone_set_by: "agent:01a0f000-0000-7000-8000-000000000099",
        },
      }),
  });
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
      </SavePageProvider>
    </StoryProviders>,
  );
  expect(
    await screen.findByText(englishCopy["account.timezoneSetByAgent"]),
  ).toBeInTheDocument();
});

it("saves the picked time zone as the user's own choice", async () => {
  const user = userEvent.setup();
  const writes: unknown[] = [];
  serve({
    "GET /me": () => jsonResponse(meFixture({})),
    "PUT /me/timezone": (body) => {
      writes.push(body);
      return jsonResponse({
        ...meFixture({}).user,
        timezone: "America/New_York",
        timezone_chosen: true,
      });
    },
  });
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
        <PageSaveBar />
      </SavePageProvider>
    </StoryProviders>,
  );
  const picker = await screen.findByRole("combobox", { name: "Time zone" });
  expect(picker).toHaveTextContent("Berlin (Europe)");
  await user.click(picker);
  await user.keyboard("New York{Enter}");
  expect(picker).toHaveTextContent("New York (America)");
  await user.click(await screen.findByRole("button", { name: "Save" }));
  await vi.waitFor(() =>
    expect(writes).toEqual([
      { timezone: "America/New_York", source: "chosen" },
    ]),
  );
});

// A Switch writes when turned, so the page's save bar never hears of it.
it("turns single-key shortcuts off for this browser on the flip", async () => {
  const user = userEvent.setup();
  serve({
    "GET /me": () => jsonResponse(meFixture({})),
  });
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
        <PageSaveBar />
      </SavePageProvider>
    </StoryProviders>,
  );
  const shortcuts = await screen.findByRole("switch", {
    name: englishCopy["account.singleKeyShortcuts"],
  });
  expect(shortcuts).toBeChecked();

  await user.click(shortcuts);
  expect(shortcuts).not.toBeChecked();
  expect(singleKeyShortcutsOn()).toBe(false);
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
});

function ThemeChoiceProbe() {
  return <output aria-label="Theme in use">{useThemeChoice()}</output>;
}

// The account menu offers the same choice and applies it on the click, so this
// row does too and the two never show different themes.
it("paints the picked appearance at once, with no save bar", async () => {
  const user = userEvent.setup();
  serve({ "GET /me": () => jsonResponse(meFixture({})) });
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
        <ThemeChoiceProbe />
        <PageSaveBar />
      </SavePageProvider>
    </StoryProviders>,
  );
  const dark = await screen.findByRole("button", { name: "Dark" });

  await user.click(dark);
  expect(dark).toHaveAttribute("aria-pressed", "true");
  expect(
    screen.getByRole("status", { name: "Theme in use" }),
  ).toHaveTextContent("dark");
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();

  act(() => setThemeChoice("light"));
  expect(screen.getByRole("button", { name: "Light" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
});

it("scrolls to the language and time zone card a setup step points at, then clears the dial", async () => {
  window.location.hash = "#/settings/account?focus=account-language";
  const scrolled: (string | null)[] = [];
  vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(function (
    this: Element,
  ) {
    scrolled.push(this.id);
  });
  serve({
    "GET /me": () => jsonResponse(meFixture({})),
  });
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
      </SavePageProvider>
    </StoryProviders>,
  );
  await screen.findByRole("combobox", { name: "Time zone" });
  await vi.waitFor(() => expect(scrolled).toEqual(["account-language"]));
  expect(window.location.hash).toBe("#/settings/account");
  window.location.hash = "";
});

it("keeps the language on screen as the account's own choice in one click", async () => {
  const user = userEvent.setup();
  const writes: unknown[] = [];
  serve({
    "GET /me": () => jsonResponse(meFixture({})),
    "PUT /me/locale": (body) => {
      writes.push(body);
      return jsonResponse({ ...meFixture({}).user, locale: "en" });
    },
  });
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
      </SavePageProvider>
    </StoryProviders>,
  );
  await user.click(await screen.findByRole("button", { name: "Keep English" }));
  await vi.waitFor(() => expect(writes).toEqual([{ locale: "en" }]));
});

it("keeps a guessed time zone as the account's own choice in one click", async () => {
  const user = userEvent.setup();
  const writes: unknown[] = [];
  serve({
    "GET /me": () => jsonResponse(meFixture({})),
    "PUT /me/timezone": (body) => {
      writes.push(body);
      return jsonResponse({ ...meFixture({}).user, timezone_chosen: true });
    },
  });
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
      </SavePageProvider>
    </StoryProviders>,
  );
  await user.click(
    await screen.findByRole("button", { name: "Keep Europe/Berlin" }),
  );
  await vi.waitFor(() =>
    expect(writes).toEqual([{ timezone: "Europe/Berlin", source: "chosen" }]),
  );
});

it("offers no keep button once the account chose both", async () => {
  serve({
    "GET /me": () => jsonResponse(meFixture({ personalChoicesMade: true })),
  });
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
      </SavePageProvider>
    </StoryProviders>,
  );
  await screen.findByRole("combobox", { name: "Time zone" });
  expect(screen.queryByRole("button", { name: /^Keep/ })).toBeNull();
});

it("states the scope of language and time zone once, with no dangling description", async () => {
  serve({
    "GET /me": () => jsonResponse(meFixture({})),
  });
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
      </SavePageProvider>
    </StoryProviders>,
  );
  const language = await screen.findByRole("combobox", { name: "Language" });
  const zone = await screen.findByRole("combobox", { name: "Time zone" });

  expect(
    screen.getAllByText(englishCopy["account.languageScope"]),
  ).toHaveLength(1);
  expect(screen.queryByText(/menus, pages and messages/)).toBeNull();
  for (const control of [language, zone]) {
    for (const id of (control.getAttribute("aria-describedby") ?? "")
      .split(" ")
      .filter(Boolean)) {
      expect(document.getElementById(id)).not.toBeNull();
    }
  }
  expect(
    screen.getByText(englishCopy["account.timezoneHelp"]),
  ).toBeInTheDocument();
  expect(screen.queryByText(/follows you to every device/)).toBeNull();
});

function mountAccount(routes: RouteMap) {
  serve(routes);
  render(
    <StoryProviders>
      <SavePageProvider>
        <AccountSettings />
        <PageSaveBar />
      </SavePageProvider>
    </StoryProviders>,
  );
}

const REMOVE = { name: englishCopy["account.pictureRemove"] };

async function askToRemove(user: UserEvent) {
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["account.pictureEdit"],
    }),
  );
  await user.click(screen.getByRole("button", REMOVE));
  return screen.findByRole("dialog", {
    name: englishCopy["account.pictureRemoveTitle"],
  });
}

it("asks before it removes the picture, then moves focus to the way to upload one", async () => {
  const user = userEvent.setup();
  const seat = meFixture({});
  let photo: string | null = "/v1/users/me/avatar?v=1";
  const removed = vi.fn();
  mountAccount({
    "GET /me": () =>
      jsonResponse({ ...seat, user: { ...seat.user, avatar_url: photo } }),
    "DELETE /me/avatar": () => {
      photo = null;
      removed();
      return jsonResponse(seat.user);
    },
  });

  const dialog = await askToRemove(user);
  expect(removed).not.toHaveBeenCalled();
  await user.click(within(dialog).getByRole("button", REMOVE));

  await vi.waitFor(() => expect(removed).toHaveBeenCalledOnce());
  await vi.waitFor(() =>
    expect(
      screen.getByRole("button", { name: englishCopy["account.pictureAdd"] }),
    ).toHaveFocus(),
  );
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("keeps a refused removal in its dialog, with the picture still there", async () => {
  const user = userEvent.setup();
  const seat = meFixture({});
  mountAccount({
    "GET /me": () =>
      jsonResponse({
        ...seat,
        user: { ...seat.user, avatar_url: "/v1/users/me/avatar?v=1" },
      }),
    "DELETE /me/avatar": () =>
      jsonResponse({ status: 500, code: "internal" }, 500),
  });
  const dialog = await askToRemove(user);
  await user.click(within(dialog).getByRole("button", REMOVE));

  expect(await within(dialog).findByRole("alert")).toBeVisible();
  expect(screen.getAllByRole("alert")).toHaveLength(1);
  await user.click(
    within(dialog).getByRole("button", { name: englishCopy["create.cancel"] }),
  );
  await vi.waitFor(() =>
    expect(
      screen.getByRole("button", { name: englishCopy["account.pictureEdit"] }),
    ).toHaveFocus(),
  );
  expect(screen.queryByRole("alert")).toBeNull();
});

it("shows the typed display name in the card's header, the saved one while the draft is empty", async () => {
  const user = userEvent.setup();
  const seat = meFixture({});
  seat.user.display_name = "Ada Lovelace";
  mountAccount({ "GET /me": () => jsonResponse(seat) });
  const header = await screen.findByRole("group", {
    name: englishCopy["account.pictureLabel"],
  });
  const heading = within(header).getByRole("heading");
  expect(heading).toHaveTextContent("Ada Lovelace");
  const field = screen.getByRole("textbox", {
    name: englishCopy["settings.displayName"],
  });

  await user.clear(field);
  expect(heading).toHaveTextContent("Ada Lovelace");
  await user.type(field, "Grace Hopper");
  expect(heading).toHaveTextContent("Grace Hopper");
  expect(within(header).getByText("GH")).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Discard" }));
  expect(heading).toHaveTextContent("Ada Lovelace");
  expect(within(header).getByText("AL")).toBeInTheDocument();
});
