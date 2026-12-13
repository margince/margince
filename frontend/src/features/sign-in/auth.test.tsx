/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LOCALES, localeNameKey, translate } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { depthBackOutOf, entryDepth } from "../../lib/historydepth";
import {
  keepReturnRoute,
  restoreReturnRoute,
  takeReturnRoute,
} from "../../lib/returnroute";
import { watchAddress } from "../../lib/router";
import { STORAGE_KEYS } from "../../lib/storage";
import { resetTheme } from "../../testing/theme-reset";
import { AuthScreen, AvailabilityScreen } from "./auth";
import { ok, render, stubApi, t } from "./auth.testkit";

const THEME_KEY = STORAGE_KEYS.theme.name;

// The unauthenticated surface (A107/ADR-0061 §12): login is the default —
// no signup mode, no workspace field, no tenant selector on the wire — and
// the forgot-password flow renders exactly when the capabilities probe
// reports it operational.

// The theme lives in one module-level store, so the case that presses the
// toggle below would otherwise hand every later case a flipped document,
// `localStorage` and store.
beforeEach(resetTheme);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  // The UI-preview switch is read from import.meta.env at the call, so a case
  // that turns it on must not leak into the next one — the default-off surface
  // is what every other case in this file asserts.
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
  window.location.hash = "";
  sessionStorage.clear();
});

describe("AuthScreen login", () => {
  it("names the screen with the form title and says nothing else about itself", async () => {
    stubApi({ password: true, password_reset: false }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);

    // The identity region holds no words: the form's own title is the page's
    // one h1, and the sub-line under it is visible.
    const headings = await screen.findAllByRole("heading", { level: 1 });
    expect(headings.map((heading) => heading.textContent)).toEqual([
      englishCopy["auth.loginTitle"],
    ]);
    expect(
      screen
        .getByText(englishCopy["auth.loginSub"])
        .classList.contains("sr-only"),
    ).toBe(false);
    // What the region no longer says, asserted because each was removed on
    // purpose and a silent return would be a change nobody asked for: the
    // greeting and its purpose line, the disclosure kicker, the send promise,
    // the handover, and the installation's own AI posture.
    expect(document.querySelector(".auth-statement")).toBeNull();
    expect(document.querySelector(".auth-purpose")).toBeNull();
    expect(screen.queryByText("Margince · AI system")).toBeNull();
    expect(screen.queryByText(/never send an email or message/)).toBeNull();
    expect(screen.queryByText(/really you/)).toBeNull();
    expect(screen.queryByText(/Configured|routing/)).toBeNull();
  });

  // Derived from LOCALES rather than listed: a hardcoded pair passes while the
  // footer quietly drops the third language, which is the one failure this
  // case exists to catch — the reader who cannot read the screen it is on.
  it("the sign-in footer offers every shipped locale", async () => {
    stubApi({ password: true, password_reset: false }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);

    for (const locale of LOCALES) {
      const name = t(localeNameKey(locale));
      expect(screen.getByRole("button", { name }), name).toBeTruthy();
    }
  });

  // The document declares ONE language (LocaleProvider, WCAG 3.1.1) and this
  // row shows three. Unmarked, a screen reader reads every name with the
  // phonemes of whichever locale is currently on — so the reader who came here
  // to find their own language is read it in a language they may not have.
  it("voices each language name in its own language", async () => {
    stubApi({ password: true, password_reset: false }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);

    for (const locale of LOCALES) {
      const name = t(localeNameKey(locale));
      const button = screen.getByRole("button", { name });
      expect(
        button.querySelector(`[lang="${locale}"]`)?.textContent,
        name,
      ).toBe(name);
    }
  });

  it("is a login form — no signup mode, no workspace field, Enter submits, no tenant header", async () => {
    const calls = stubApi({ password: true, password_reset: false }, () =>
      ok(200, { user: {}, roles: [], teams: [] }),
    );
    const onAuthed = vi.fn();
    render(<AuthScreen onAuthed={onAuthed} />);

    expect(screen.queryByLabelText(/workspace/i)).toBeNull();
    expect(
      screen.queryByText(/create (your )?workspace|create one|sign up/i),
    ).toBeNull();

    await userEvent.type(screen.getByLabelText("Email"), "ada@example.com");
    // Enter inside the real <form> submits — no button click needed.
    await userEvent.type(
      screen.getByLabelText("Password"),
      "correct-horse-battery{enter}",
    );

    await waitFor(() => expect(onAuthed).toHaveBeenCalled());
    const request = calls[0];
    expect(String(request?.url)).toContain("/v1/auth/login");
    expect(request?.headers.has("X-Workspace-Slug")).toBe(false);
  });

  // The page's own words, in the page's language: a browser's bubble speaks the
  // browser's language, whatever the reader chose at the foot of the form.
  it("names an empty or malformed field in the page's language, not the browser's", async () => {
    const user = userEvent.setup();
    const calls = stubApi({ password: true, password_reset: false }, () =>
      ok(200, { user: {}, roles: [], teams: [] }),
    );
    render(<AuthScreen onAuthed={vi.fn()} />);
    await user.click(await screen.findByRole("button", { name: "Deutsch" }));

    await user.click(screen.getByRole("button", { name: "Anmelden" }));
    expect(screen.getByText(translate("de", "auth.emailMissing"))).toBeTruthy();
    expect(
      screen.getByText(translate("de", "auth.passwordMissing")),
    ).toBeTruthy();

    await user.type(screen.getByLabelText("E-Mail"), "not-an-email");
    await user.type(screen.getByLabelText("Passwort"), "a-password{enter}");
    expect(
      screen.getByText(translate("de", "auth.emailMalformed")),
    ).toBeTruthy();
    expect(
      screen.queryByText(translate("de", "auth.passwordMissing")),
    ).toBeNull();
    expect(calls).toHaveLength(0);
  });

  it("does not show success until the authenticated session probe succeeds", async () => {
    stubApi({ password: true, password_reset: false }, () =>
      ok(200, { user: {}, roles: [], teams: [] }),
    );
    const probe = vi.fn().mockRejectedValue(new Error("session rejected"));
    const { container } = render(<AuthScreen onAuthed={probe} />);

    await userEvent.type(screen.getByLabelText("Email"), "ada@example.com");
    await userEvent.type(
      screen.getByLabelText("Password"),
      "correct-horse-battery{enter}",
    );

    expect((await screen.findByRole("alert")).textContent).toContain(
      englishCopy["auth.connectionTitle"],
    );
    expect(probe).toHaveBeenCalledOnce();
    expect(
      container.querySelector<HTMLElement>(".auth-surface")?.dataset.authPhase,
    ).toBe("error");
  });

  it("answers bad credentials with the one non-enumerating message, keeps the email, clears the password", async () => {
    stubApi({ password: true, password_reset: false }, () =>
      ok(401, {
        title: "unauthorized",
        detail: "invalid email or password",
      }),
    );
    render(<AuthScreen onAuthed={vi.fn()} />);

    await userEvent.type(screen.getByLabelText("Email"), "ada@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "wrong{enter}");

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain(englishCopy["auth.errCredentials"]);
    expect(screen.getByLabelText("Email")).toHaveProperty(
      "value",
      "ada@example.com",
    );
    // §9.2: a rejected credential clears the password for the retry.
    expect(screen.getByLabelText("Password")).toHaveProperty("value", "");
  });

  it("presents rate limiting as its own actionable state, never a credential error", async () => {
    stubApi({ password: true, password_reset: false }, () =>
      ok(429, { title: "budget exceeded" }),
    );
    render(<AuthScreen onAuthed={vi.fn()} />);

    await userEvent.type(screen.getByLabelText("Email"), "ada@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "whatever{enter}");

    const alert = await screen.findByRole("alert");
    // The budget refills within a minute, so the sentence names that wait.
    expect(alert.textContent).toContain(englishCopy["auth.errRateLimited"]);
  });

  it("presents a server outage as connectivity, not wrong credentials", async () => {
    stubApi({ password: true, password_reset: false }, () =>
      ok(500, { title: "boom" }),
    );
    render(<AuthScreen onAuthed={vi.fn()} />);

    await userEvent.type(screen.getByLabelText("Email"), "ada@example.com");
    await userEvent.type(screen.getByLabelText("Password"), "whatever{enter}");

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain(englishCopy["auth.connectionTitle"]);
  });

  it("restores a deep link after login instead of forcing the Brief", async () => {
    stubApi({ password: true, password_reset: false }, () =>
      ok(200, { user: {}, roles: [], teams: [] }),
    );
    window.location.hash = "#/deals/d-42";
    render(<AuthScreen onAuthed={vi.fn()} />);

    await userEvent.type(screen.getByLabelText("Email"), "ada@example.com");
    await userEvent.type(
      screen.getByLabelText("Password"),
      "correct-horse-battery{enter}",
    );

    await waitFor(() => expect(window.location.hash).toBe("#/deals/d-42"));
  });

  it("keeps an emailed approval link through a password sign-in", async () => {
    stubApi({ password: true, password_reset: false }, () =>
      ok(200, { user: {}, roles: [], teams: [] }),
    );
    window.location.hash = "#/home?approval=ap-7";
    render(<AuthScreen onAuthed={vi.fn()} />);

    await userEvent.type(screen.getByLabelText("Email"), "ada@example.com");
    await userEvent.type(
      screen.getByLabelText("Password"),
      "correct-horse-battery{enter}",
    );

    await waitFor(() =>
      expect(window.location.hash).toBe("#/home?approval=ap-7"),
    );
  });

  it("renders the session notices the boundary hands it", async () => {
    stubApi({ password: true, password_reset: false }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} notice="session-expired" />);
    expect(
      await screen.findByText(englishCopy["auth.noticeSessionExpired"]),
    ).toBeTruthy();
    cleanup();

    stubApi({ password: true, password_reset: false }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} notice="signed-out" />);
    expect(
      await screen.findByText(englishCopy["auth.noticeSignedOut"]),
    ).toBeTruthy();
  });

  it("hides the forgot-password link when the capability is off, shows it when on", async () => {
    stubApi({ password: true, password_reset: false }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);
    await screen.findByLabelText("Email");
    expect(screen.queryByText(englishCopy["auth.forgotLink"])).toBeNull();
    expect(screen.getByText(t("auth.forgotAskAdmin"))).toBeTruthy();
    cleanup();

    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);
    expect(
      await screen.findByText(englishCopy["auth.forgotLink"]),
    ).toBeTruthy();
    expect(screen.queryByText(t("auth.forgotAskAdmin"))).toBeNull();
  });

  // The reset UI-preview switch (app/ui-preview.ts), on the screen. The capability
  // is `false` in both halves — the running installation's own answer, since it
  // has no mailer — so the switch is the only difference, which is the property
  // this pair exists to pin.
  it("draws the forgot-password link on a false capability only under the UI-preview switch", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => undefined);
    stubApi({ password: true, password_reset: false }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);
    await screen.findByLabelText("Email");
    expect(screen.queryByText(englishCopy["auth.forgotLink"])).toBeNull();
    cleanup();

    vi.stubEnv("VITE_UI_PREVIEW_RESET", "1");
    stubApi({ password: true, password_reset: false }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);
    expect(
      await screen.findByText(englishCopy["auth.forgotLink"]),
    ).toBeTruthy();
  });

  // §12: the two fields keep their VISIBLE labels, which is where this build
  // deliberately parts company with the reference artifact — it names its fields
  // with a placeholder and an aria-label. A placeholder is not a label: it
  // disappears the moment the field has content (WCAG 3.3.2). The bordered shell
  // must not quietly move the accessible name onto itself either.
  it("names both fields with a real label, not a placeholder", async () => {
    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);
    for (const name of ["Email", "Password"]) {
      const field = await screen.findByLabelText(name);
      expect(field.tagName).toBe("INPUT");
      // The accessible name comes from the <label>, so it survives typing.
      expect(field.getAttribute("aria-label")).toBeNull();
    }
  });

  // §6.7: the legal line states that ACCESS is restricted — never that data is
  // safe, encrypted, sovereign or compliant, because those are outcome claims the
  // installation's own configuration can contradict (VOICE-RULE-7).
  it("states that access is restricted, and nothing about the data", async () => {
    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);
    expect(
      await screen.findByText(englishCopy["auth.legalProtected"]),
    ).toBeTruthy();
    expect(
      screen.queryByText(/encrypted|compliant|sovereign|your data is safe/i),
    ).toBeNull();
    // Off-site and in a new tab, so the typed email survives the click.
    const privacy = screen.getByRole("link", { name: "Privacy" });
    expect(privacy.getAttribute("href")).toBe("https://margince.com/privacy/");
    expect(privacy.getAttribute("target")).toBe("_blank");
    expect(privacy.getAttribute("rel")).toContain("noopener");
    expect(screen.queryByRole("link", { name: "Terms" })).toBeNull();
  });

  // The theme is readable before anyone signs in, so it has to be changeable
  // there too — the toggle used to exist only in the authenticated top bar.
  it("changes the document theme from the legal row", async () => {
    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);

    const toggle = await screen.findByRole("button", {
      name: t("theme.toDark"),
    });
    await userEvent.click(toggle);

    expect(document.documentElement.dataset.theme).toBe("dark");
    // The label names the theme the press would move TO, so it has to flip with
    // the press — a stale label sends a reader the wrong way.
    expect(toggle.getAttribute("aria-label")).toBe(t("theme.toLight"));
    expect(window.localStorage.getItem(THEME_KEY)).toBe("dark");
  });
});

// §19/§11, and now the markup exists — so the gate has to be the CAPABILITY
// rather than the absence of a component. Both directions, because only ever
// testing the empty case is what let the block go unbuilt for so long.
/**
 * The text that NAMES a provider button.
 *
 * A button carrying the phone layout's short brand word has two label spans: an
 * `.sr-only` copy of the served label, which is what assistive tech reads, and an
 * `aria-hidden` visible one. A button whose served label has no recognised brand
 * word has a single span and no `.sr-only` copy. Reading whichever exists is how
 * these tests assert the name without depending on which layout the button was
 * rendered for.
 */
describe("OIDC failure notice", () => {
  it("shows a neutral notice when the address carries the callback's failure marker, then scrubs it", async () => {
    window.location.hash = "#/login?oidc=failed";
    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);

    expect(await screen.findByText(t("auth.noticeOidcFailed"))).toBeTruthy();
    expect(window.location.hash).toBe("");
  });

  it("puts back the link a failed provider sign-in started from", async () => {
    window.location.hash = "#/home?approval=ap-7";
    keepReturnRoute();
    window.location.hash = "#/login?oidc=failed";
    restoreReturnRoute();
    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);

    expect(await screen.findByText(t("auth.noticeOidcFailed"))).toBeTruthy();
    expect(window.location.hash).toBe("#/home?approval=ap-7");
  });

  // A provider sign-in begun on the consent screen fails back to that screen,
  // so an MCP client's window keeps its opener and the request survives.
  it("shows the notice on the consent screen and puts its request back", async () => {
    const request = "#/oauth-consent?client_id=cl-1&state=s";
    globalThis.history.replaceState(null, "", `/consent${request}`);
    keepReturnRoute();
    globalThis.history.replaceState(
      null,
      "",
      "/consent#/oauth-consent?oidc=failed",
    );
    restoreReturnRoute();
    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);

    expect(await screen.findByText(t("auth.noticeOidcFailed"))).toBeTruthy();
    expect(window.location.pathname).toBe("/consent");
    expect(window.location.hash).toBe(request);
    globalThis.history.replaceState(null, "", "/");
  });

  // The consent path holds no other screen, so the sign-in screen is reloaded
  // at the root. The notice must reach the reader there.
  it("carries the notice to the root when no consent request was kept", async () => {
    const reload = vi
      .spyOn(globalThis.location, "replace")
      .mockImplementation(() => undefined);
    globalThis.history.replaceState(
      null,
      "",
      "/consent#/oauth-consent?oidc=failed",
    );
    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);

    expect(await screen.findByText(t("auth.noticeOidcFailed"))).toBeTruthy();
    await waitFor(() =>
      expect(reload).toHaveBeenCalledWith("/#/login?oidc=failed"),
    );
    globalThis.history.replaceState(null, "", "/");
  });

  it("keeps a route that is not a consent request for the screen at the root", async () => {
    const reload = vi
      .spyOn(globalThis.location, "replace")
      .mockImplementation(() => undefined);
    globalThis.history.replaceState(null, "", "/consent#/deals?stage=won");
    keepReturnRoute();
    globalThis.history.replaceState(
      null,
      "",
      "/consent#/oauth-consent?oidc=failed",
    );
    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);

    await waitFor(() =>
      expect(reload).toHaveBeenCalledWith("/#/login?oidc=failed"),
    );
    expect(takeReturnRoute()).toBe("#/deals?stage=won");
    globalThis.history.replaceState(null, "", "/");
  });

  it("stays silent for an ordinary address", async () => {
    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);
    await screen.findByLabelText("Email");
    expect(screen.queryByText(t("auth.noticeOidcFailed"))).toBeNull();
  });

  // A later, unrelated remount of AuthScreen within the same page — a
  // session expiring and sending the reader back to login, say — must not
  // replay a marker that was already consumed and scrubbed from the
  // address. This is the exact case a page-lifetime memo would get wrong:
  // it would keep answering the FIRST mount's verdict forever.
  it("does not replay the notice on a later, unrelated mount", async () => {
    window.location.hash = "#/login?oidc=failed";
    stubApi({ password: true, password_reset: true }, () => ok(200));
    const { unmount } = render(<AuthScreen onAuthed={vi.fn()} />);
    expect(await screen.findByText(t("auth.noticeOidcFailed"))).toBeTruthy();
    unmount();

    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);
    await screen.findByLabelText("Email");
    expect(screen.queryByText(t("auth.noticeOidcFailed"))).toBeNull();
  });
});

// The password step answers 202 with a challenge and no session; the code step
// trades that challenge and one code for the session.
describe("AuthScreen second factor", () => {
  const CHALLENGE = "signed-challenge";

  function stubSecondFactor(answerCode: (request: Request) => Response) {
    return stubApi({ password: true, password_reset: false }, (request) =>
      new URL(request.url).pathname.endsWith("/auth/login")
        ? ok(202, { mfa_challenge: CHALLENGE })
        : answerCode(request),
    );
  }

  async function passPasswordStep() {
    const user = userEvent.setup();
    await user.type(screen.getByLabelText("Email"), "ada@example.com");
    await user.type(
      screen.getByLabelText("Password"),
      "correct-horse-battery{enter}",
    );
    await screen.findByLabelText(t("auth.mfaCode"));
    return user;
  }

  it("asks for a code after a 202 and does not treat it as signed in", async () => {
    stubSecondFactor(() => ok(200, { user: {}, roles: [], teams: [] }));
    const onAuthed = vi.fn();
    const { container } = render(<AuthScreen onAuthed={onAuthed} />);

    await passPasswordStep();

    expect(screen.getByText(t("auth.mfaTitle"))).toBeTruthy();
    expect(screen.queryByLabelText("Password")).toBeNull();
    expect(
      screen.getByLabelText(t("auth.mfaCode")).getAttribute("autocomplete"),
    ).toBe("one-time-code");
    expect(onAuthed).not.toHaveBeenCalled();
    expect(
      container.querySelector<HTMLElement>(".auth-surface")?.dataset.authPhase,
    ).toBe("idle");
  });

  it("posts the challenge with the code and signs in on 200", async () => {
    const calls = stubSecondFactor(() =>
      ok(200, { user: {}, roles: [], teams: [] }),
    );
    const onAuthed = vi.fn();
    render(<AuthScreen onAuthed={onAuthed} />);

    const user = await passPasswordStep();
    await user.type(screen.getByLabelText(t("auth.mfaCode")), "123 456{enter}");

    await waitFor(() => expect(onAuthed).toHaveBeenCalledOnce());
    const request = calls.find((call) => call.url.endsWith("/auth/mfa"));
    expect(await request?.json()).toEqual({
      mfa_challenge: CHALLENGE,
      code: "123456",
    });
    expect(window.location.hash).toBe("#/home");
  });

  // A recovery code is case-sensitive base64url, so it reaches the server as
  // typed, letters, dashes and underscores included.
  it("accepts a recovery code as typed", async () => {
    const calls = stubSecondFactor(() =>
      ok(200, { user: {}, roles: [], teams: [] }),
    );
    const onAuthed = vi.fn();
    render(<AuthScreen onAuthed={onAuthed} />);

    const user = await passPasswordStep();
    await user.type(
      screen.getByLabelText(t("auth.mfaCode")),
      "aB3-x_9QzK2mPw{enter}",
    );

    await waitFor(() => expect(onAuthed).toHaveBeenCalledOnce());
    const request = calls.find((call) => call.url.endsWith("/auth/mfa"));
    expect((await request?.json())?.code).toBe("aB3-x_9QzK2mPw");
  });

  it("refuses a wrong or expired code with one message and clears the field", async () => {
    stubSecondFactor(() => ok(401, { title: "unauthorized" }));
    const onAuthed = vi.fn();
    render(<AuthScreen onAuthed={onAuthed} />);

    const user = await passPasswordStep();
    await user.type(screen.getByLabelText(t("auth.mfaCode")), "000000{enter}");

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe(t("auth.mfaErrCode"));
    expect(screen.getByLabelText(t("auth.mfaCode"))).toHaveProperty(
      "value",
      "",
    );
    expect(onAuthed).not.toHaveBeenCalled();
  });

  it("presents rate limiting on the code step as its own state", async () => {
    stubSecondFactor(() => ok(429, { title: "budget exceeded" }));
    render(<AuthScreen onAuthed={vi.fn()} />);

    const user = await passPasswordStep();
    await user.type(screen.getByLabelText(t("auth.mfaCode")), "123456{enter}");

    expect((await screen.findByRole("alert")).textContent).toBe(
      t("auth.errRateLimited"),
    );
    expect(screen.getByLabelText(t("auth.mfaCode"))).toHaveProperty(
      "value",
      "123456",
    );
  });

  it("returns to the password step", async () => {
    stubSecondFactor(() => ok(200, { user: {}, roles: [], teams: [] }));
    render(<AuthScreen onAuthed={vi.fn()} />);

    const user = await passPasswordStep();
    await user.click(
      screen.getByRole("button", { name: t("auth.backToLogin") }),
    );

    expect(await screen.findByLabelText("Password")).toBeTruthy();
    expect(screen.queryByLabelText(t("auth.mfaCode"))).toBeNull();
  });
});

describe("AuthScreen forgot password", () => {
  it("requests the reset and confirms neutrally", async () => {
    const calls = stubApi({ password: true, password_reset: true }, () =>
      ok(202),
    );
    render(<AuthScreen onAuthed={vi.fn()} />);

    await userEvent.click(
      await screen.findByText(englishCopy["auth.forgotLink"]),
    );
    await userEvent.type(
      screen.getByLabelText("Email"),
      "ada@example.com{enter}",
    );

    expect(
      await screen.findByText(englishCopy["auth.forgotSentTitle"]),
    ).toBeTruthy();
    expect(String(calls[0]?.url)).toContain("/v1/auth/forgot-password");
  });

  it("moves focus to the new form's title on each switch", async () => {
    const user = userEvent.setup();
    stubApi({ password: true, password_reset: true }, () => ok(202));
    render(<AuthScreen onAuthed={vi.fn()} />);

    await user.click(await screen.findByText(englishCopy["auth.forgotLink"]));
    const forgot = await screen.findByRole("heading", {
      level: 1,
      name: englishCopy["auth.forgotTitle"],
    });
    expect(document.activeElement).toBe(forgot);

    await user.type(screen.getByLabelText("Email"), "ada@example.com{enter}");
    const sent = await screen.findByRole("heading", {
      level: 1,
      name: englishCopy["auth.forgotSentTitle"],
    });
    expect(document.activeElement).toBe(sent);
  });

  it("keeps one h1, the form title, when the form switches", async () => {
    stubApi({ password: true, password_reset: true }, () => ok(202));
    render(<AuthScreen onAuthed={vi.fn()} />);

    await userEvent.click(
      await screen.findByText(englishCopy["auth.forgotLink"]),
    );

    const headings = await screen.findAllByRole("heading", { level: 1 });
    expect(headings.map((heading) => heading.textContent)).toEqual([
      englishCopy["auth.forgotTitle"],
    ]);
  });
});

// Every password field on this surface, DERIVED from the rendered form rather
// than named one by one: the autocomplete token is what makes a field a password
// field to a browser and to a password manager, and it survives the reveal (the
// `type` does not). A field this surface grows later is therefore covered by the
// obligation without anyone extending a list — which is the whole point, because
// a missing reveal looks exactly like a field nobody got round to.
async function expectEveryPasswordFieldRevealable() {
  const fields = [
    ...document.querySelectorAll<HTMLInputElement>(
      'input[autocomplete$="-password"]',
    ),
  ];
  expect(fields.length).toBeGreaterThan(0);
  for (const input of fields) {
    const field = input.closest(".field");
    expect(field, input.name).toBeTruthy();
    const reveal = field?.querySelector<HTMLButtonElement>(".field-reveal");
    expect(reveal, input.name).toBeTruthy();
    expect(input.type, input.name).toBe("password");
    expect(reveal?.getAttribute("aria-label")).toBe(
      englishCopy["auth.showPassword"],
    );
    expect(reveal?.getAttribute("aria-pressed")).toBe("false");

    if (reveal) {
      await userEvent.click(reveal);
    }
    expect(input.type, input.name).toBe("text");
    expect(reveal?.getAttribute("aria-label")).toBe(
      englishCopy["auth.hidePassword"],
    );
    expect(reveal?.getAttribute("aria-pressed")).toBe("true");

    if (reveal) {
      await userEvent.click(reveal);
    }
    expect(input.type, input.name).toBe("password");
  }
}

describe("password reveal", () => {
  it("covers the sign-in password", async () => {
    stubApi({ password: true, password_reset: false }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);
    await screen.findByLabelText("Password");

    await expectEveryPasswordFieldRevealable();
  });

  // The one that was missing, and the worse of the two to get wrong: a mistyped
  // sign-in password is refused by the server, while a mistyped NEW password just
  // becomes the password — there is no confirm field to disagree with it.
  it("covers the new password behind the emailed link", async () => {
    stubApi({ password: true, password_reset: true }, () => ok(204));
    vi.stubGlobal("location", {
      ...window.location,
      pathname: "/",
      hash: "#/reset-password?token=reveal-probe-token",
      origin: "http://localhost",
    });
    render(<AuthScreen onAuthed={vi.fn()} />);
    await screen.findByLabelText(englishCopy["auth.newPassword"]);

    await expectEveryPasswordFieldRevealable();
  });
});

// The sign-in screen rewrites the address of the entry it is on. The entry keeps
// its place in the app's history, so a later Back still knows what is behind it.
describe("AuthScreen rewriting its own entry", () => {
  let unwatch: () => void = () => undefined;

  afterEach(() => unwatch());

  // Each move delivered and counted before the next one starts.
  async function arrive(hash: string) {
    const moved = new Promise((resolve) =>
      globalThis.addEventListener("hashchange", resolve, { once: true }),
    );
    globalThis.location.hash = hash;
    await moved;
  }

  async function startCounting() {
    globalThis.history.replaceState(null, "", "#/home");
    unwatch = watchAddress(() => undefined);
    await arrive("#/deals");
  }

  it("keeps the depth of the entry it clears the failure marker from", async () => {
    await startCounting();
    await arrive("#/login?oidc=failed");
    stubApi({ password: true, password_reset: true }, () => ok(200));
    render(<AuthScreen onAuthed={vi.fn()} />);
    expect(await screen.findByText(t("auth.noticeOidcFailed"))).toBeTruthy();
    await waitFor(() => expect(window.location.hash).toBe(""));

    await arrive("#/deals");
    expect(entryDepth()).toBe(3);
    globalThis.history.back();
    expect(entryDepth()).toBe(2);
    expect(depthBackOutOf(() => false)).toBe(1);
  });

  it("keeps the depth of the entry it clears the reset route from", async () => {
    await startCounting();
    await arrive("#/reset-password?token=good-token");
    stubApi({ password: true, password_reset: true }, () => ok(204));
    render(<AuthScreen onAuthed={vi.fn()} />);
    await userEvent.type(
      await screen.findByLabelText(englishCopy["auth.newPassword"]),
      "an entirely new password{enter}",
    );
    await userEvent.click(
      await screen.findByRole("button", { name: t("auth.backToLogin") }),
    );
    expect(window.location.hash).toBe("");

    expect(entryDepth()).toBe(2);
    expect(depthBackOutOf(() => false)).toBe(1);
  });
});

describe("AvailabilityScreen", () => {
  it("presents connectivity and installation problems as availability with a retry", async () => {
    // The connection screen checks the session on mount; that check must meet
    // a refused network rather than a real one.
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new TypeError("Failed to fetch");
      }),
    );
    const onRetry = vi.fn();
    render(<AvailabilityScreen kind="connection" onRetry={onRetry} />);
    expect(
      screen.getByRole("heading", {
        level: 1,
        name: englishCopy["auth.connectionTitle"],
      }),
    ).toBeTruthy();
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    await userEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(onRetry).toHaveBeenCalled();
    cleanup();

    render(<AvailabilityScreen kind="installation" onRetry={vi.fn()} />);
    expect(
      screen.getByRole("heading", {
        level: 1,
        name: englishCopy["auth.unavailableTitle"],
      }),
    ).toBeTruthy();
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    // No credential fields: this is not a login problem.
    expect(screen.queryByLabelText("Email")).toBeNull();
  });

  // The refusal must add no signal an attacker can probe with. It is one static
  // catalog string with no interpolation slot, so an unknown address, an
  // invited one and an active one all produce the same words — the same reason
  // /auth/login refuses without saying which half was wrong.
  //
  // Held as a property of the STRING rather than by rendering three accounts:
  // the notice is driven by the redirect's hash and never by a response, so a
  // render-based test would pass no matter what the server had said.
  it("says the same thing whichever account was tried", () => {
    for (const locale of LOCALES) {
      const notice = translate(locale, "auth.noticeOidcFailed");
      expect(notice).not.toMatch(/\{[^}]+\}/);
      // And it still tells the one contact who is genuinely stuck what to do.
      expect(notice.length).toBeGreaterThan(40);
    }
  });

  // Every provider's callback fails to the same address, so the notice cannot
  // know which provider was used and names none.
  it("names no provider, since every provider fails to the same address", () => {
    for (const locale of LOCALES) {
      expect(translate(locale, "auth.noticeOidcFailed")).not.toMatch(
        /google|microsoft/i,
      );
    }
  });
});
