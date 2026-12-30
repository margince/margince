// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  notifyManager,
  QueryClient,
  QueryClientProvider,
} from "@tanstack/react-query";
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "./App";
import { LocaleProvider } from "./i18n";
import { en } from "./i18n/en";
import { resetToSignedOut } from "./lib/session";
import { STORAGE_KEYS } from "./lib/storage";
import { meFixture } from "./testing/mefixture";
import { settingsBackend } from "./testing/settings.testkit";
// Loaded while the file is collected, so a case never waits on its first compile.
import "./App.settings";
import "./features/settings/account-settings";
import "./features/sign-in/auth";
import "./features/sign-in/forcedmfa";

// An answer is on screen once `probe` returns. So a page that must stay away is
// looked for after the app has drawn the failure.
notifyManager.setScheduler(queueMicrotask);

afterEach(() => {
  cleanup();
  window.location.hash = "";
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
});

type Answer = () => Response | Promise<Response>;

const problem =
  (status: number, code: string): Answer =>
  () =>
    Response.json({ code }, { status });

const readerNamed = (id: string, email: string) => {
  const me = meFixture();
  return { ...me, user: { ...me.user, id, email } };
};
const ANNA = readerNamed("anna", "anna@acme.test");
const BEN = readerNamed("ben", "ben@acme.test");

const signedInAs =
  (me: typeof ANNA): Answer =>
  () =>
    Response.json(me);
const refused = problem(401, "unauthorized");
const unavailable = problem(503, "service_unavailable");
const broken = problem(500, "internal");
const hanging: Answer = () => new Promise<Response>(() => undefined);
const unreachable: Answer = () => {
  throw new TypeError("Failed to fetch");
};

/** The app on its Account page. `probe` sets what /me answers and asks it. */
async function openAs(first: Answer) {
  let answer = first;
  const backend = settingsBackend();
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const { pathname } = new URL(
        String(input instanceof Request ? input.url : input),
        "http://localhost",
      );
      if (pathname === "/v1/me") return answer();
      return backend(input);
    }),
  );
  window.location.hash = "#/settings/account";
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <App />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const answerWith = (next: Answer) => {
    answer = next;
  };
  const probe = async (next: Answer) => {
    answerWith(next);
    await act(() => client.refetchQueries({ queryKey: ["me"], exact: true }));
  };
  /** Asks /me and does not wait for the answer. */
  const ask = (next: Answer) => {
    answerWith(next);
    act(() => {
      void client.refetchQueries({ queryKey: ["me"], exact: true });
    });
  };
  const signOut = async (next: Answer) => {
    answerWith(next);
    await act(() => resetToSignedOut(client));
  };
  const goTo = (hash: string) => {
    window.location.hash = hash;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  };
  return { probe, ask, answerWith, signOut, goTo };
}

const signInScreen = () =>
  screen.findByRole("heading", { name: en["auth.loginTitle"] });
const page = (me: typeof ANNA) => screen.queryByText(me.user.email);
const openPage = (me: typeof ANNA) => screen.findByText(me.user.email);

// As the browser reports it here: the mark is gone before the event lands.
function signOutElsewhere() {
  const { name } = STORAGE_KEYS.sessionSeen;
  localStorage.removeItem(name);
  window.dispatchEvent(
    new StorageEvent("storage", { key: name, newValue: null }),
  );
}

describe("an outage after /me has answered", () => {
  it.each([
    ["a 503", unavailable],
    ["a 500", broken],
    ["a lost connection", unreachable],
  ])("leaves the same page standing through %s", async (_, failure) => {
    const app = await openAs(signedInAs(ANNA));
    const before = await openPage(ANNA);

    await app.probe(failure);

    // The same node: a page taken down and drawn again would hold no draft.
    expect(page(ANNA)).toBe(before);
    expect(
      screen.getByText(en["connectivity.unconfirmed.title"]),
    ).toBeVisible();
  });
});

describe("the end of a session, with an outage around it", () => {
  it("sends the reader to sign-in at once when an outage ends in a refusal", async () => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    await app.probe(unavailable);
    await app.probe(refused);
    expect(await signInScreen()).toBeVisible();
    expect(page(ANNA)).toBeNull();
  });

  it.each([
    ["no body", null],
    ["a null body", "null"],
  ])("reads a refusal with %s as a refusal", async (_, body) => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    await app.probe(() => new Response(body, { status: 401 }));
    expect(await signInScreen()).toBeVisible();
  });

  it("never brings the page back when an outage follows the refusal", async () => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    await app.probe(refused);
    await signInScreen();
    // Twice, since the second failure follows an outage and not the refusal.
    for (const failure of [unavailable, unreachable]) {
      await app.probe(failure);
      expect(page(ANNA)).toBeNull();
    }
    expect(await screen.findByText(en["auth.connectionTitle"])).toBeVisible();
  });

  it("shows the connection screen when an outage meets a chosen sign-out", async () => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    await app.probe(unavailable);
    await app.signOut(unreachable);
    expect(await screen.findByText(en["auth.connectionTitle"])).toBeVisible();
    expect(page(ANNA)).toBeNull();
  });

  it("drops the page in an outage once another tab has signed out", async () => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    act(() => {
      signOutElsewhere();
      // Someone else signs in over there before this tab asks again.
      const { name } = STORAGE_KEYS.sessionSeen;
      window.dispatchEvent(
        new StorageEvent("storage", { key: name, newValue: "1" }),
      );
    });
    await app.probe(unavailable);
    expect(await screen.findByText(en["auth.unavailableTitle"])).toBeVisible();
    expect(page(ANNA)).toBeNull();
  });

  it("shows only the next reader after a switch, through an outage in between", async () => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    await app.probe(refused);
    await app.probe(unavailable);
    await app.probe(signedInAs(BEN));
    const theirs = await openPage(BEN);
    expect(page(ANNA)).toBeNull();

    await app.probe(unavailable);
    expect(page(BEN)).toBe(theirs);
    expect(page(ANNA)).toBeNull();
  });

  it("holds a confined account to its one task through an outage", async () => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    await app.probe(problem(403, "mfa_enrolment_required"));
    await screen.findByRole("heading", { name: en["forcedMfa.pageTitle"] });
    await app.probe(unavailable);
    expect(
      screen.getByRole("heading", { name: en["forcedMfa.pageTitle"] }),
    ).toBeVisible();
    expect(page(ANNA)).toBeNull();
  });

  it("keeps a confined account out when it leaves the task and comes back in an outage", async () => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    await app.probe(problem(403, "mfa_enrolment_required"));
    await screen.findByRole("heading", { name: en["forcedMfa.pageTitle"] });
    await app.probe(unavailable);
    act(() => app.goTo("#/preferences/tok"));
    act(() => app.goTo("#/settings/account"));
    expect(await screen.findByText(en["auth.unavailableTitle"])).toBeVisible();
    expect(page(ANNA)).toBeNull();
  });

  it("takes down a page that stands in an outage when another tab signs out", async () => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    await app.probe(unavailable);
    act(signOutElsewhere);
    expect(await screen.findByText(en["auth.unavailableTitle"])).toBeVisible();
    expect(page(ANNA)).toBeNull();
    expect(localStorage.getItem(STORAGE_KEYS.sessionSeen.name)).toBeNull();
  });

  it("keeps the page down when a read that hung through the sign-out is dropped", async () => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    await app.probe(unavailable);
    app.ask(hanging);
    act(signOutElsewhere);
    expect(await screen.findByText(en["auth.unavailableTitle"])).toBeVisible();
    // Leaving the app drops its read, and the query goes back to the 503.
    act(() => app.goTo("#/preferences/tok"));
    act(() => app.goTo("#/settings/account"));
    expect(await screen.findByText(en["auth.unavailableTitle"])).toBeVisible();
    expect(page(ANNA)).toBeNull();
  });

  it("asks again when an answer was on its way as another tab signed out", async () => {
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    let asked = 0;
    await app.probe(() => {
      asked += 1;
      if (asked > 1) return refused();
      signOutElsewhere();
      return signedInAs(ANNA)();
    });
    expect(await signInScreen()).toBeVisible();
    expect(asked).toBe(2);
    expect(page(ANNA)).toBeNull();
  });

  it("does not bring the page back after a password reset in its tab", async () => {
    const user = userEvent.setup();
    const app = await openAs(signedInAs(ANNA));
    await openPage(ANNA);
    act(() => app.goTo("#/reset-password?token=tok"));
    await user.type(
      await screen.findByLabelText(en["auth.newPassword"]),
      "an entirely new password{enter}",
    );
    await screen.findByText(en["auth.resetDoneTitle"]);
    app.answerWith(unavailable);
    act(() => app.goTo("#/settings/account"));
    expect(await screen.findByText(en["auth.unavailableTitle"])).toBeVisible();
    expect(page(ANNA)).toBeNull();
  });

  it("keeps a locked installation locked through an outage", async () => {
    const app = await openAs(signedInAs({ ...ANNA, trial_ended: true }));
    const lock = await screen.findByText(en["trial.locked.title"]);
    await app.probe(unavailable);
    expect(lock).toBeInTheDocument();
    expect(page(ANNA)).toBeNull();
  });
});

describe("an outage before /me has ever answered", () => {
  it.each([
    ["a 503", unavailable, en["auth.unavailableTitle"]],
    ["a 500", broken, en["auth.connectionTitle"]],
    ["a lost connection", unreachable, en["auth.connectionTitle"]],
  ])("shows the availability screen for %s", async (_, failure, title) => {
    await openAs(failure);
    expect(await screen.findByText(title)).toBeVisible();
    expect(screen.queryByText(en["connectivity.unconfirmed.title"])).toBeNull();
  });
});
