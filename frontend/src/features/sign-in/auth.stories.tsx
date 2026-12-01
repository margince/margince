import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { AuthExperience } from "../../components/auth-core";
import type { Locale } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { type AuthNotice, AuthScreen, AvailabilityScreen } from "./auth";
import { ProviderButtons } from "./auth-providers";
import { MfaForm } from "./auth-signin";

/**
 * The unauthenticated surface, whole (ADR-0076).
 *
 * The Core is a design-system primitive, so its own states live in
 * `Components/AI and provenance/Margince core`; these stories are about the
 * SURFACE — the two regions, the runtime posture the identity region reads from
 * the server, the two narrow layouts where the regions stop being side by
 * side, and the states that are not a failed password.
 *
 * Two kinds of failure are treated differently here, and the split is an
 * argument rather than an accident. A LOGIN failure changes one sentence, so the
 * credential error, the login rate limit and the pending button are still not in
 * this catalog — they are asserted in `auth.test.tsx`, where a sentence can be
 * compared instead of eyeballed. A RESET failure changes what the surface
 * OFFERS: only a token verdict may offer "Request a new link", because minting
 * one supersedes the token the user is still holding. That is a difference in
 * controls, so each of the four is a story, driven through a real submit.
 */
const meta: Meta = {
  title: "Signed out/Sign-in surface",
  parameters: {
    layout: "fullscreen",
    // Two widths, named after the RULE each one exercises rather than after a
    // device: the surface changes shape at 959 and again at 560, and "iPad Pro
    // 11-in" tells a reviewer nothing about which of those is in force. The
    // viewport tool ships inside Storybook itself, so this adds no addon to
    // `.storybook/main.ts`.
    viewport: {
      options: {
        stacked: {
          name: "Stacked (max 959px)",
          styles: { width: "834px", height: "1180px" },
        },
        taskOnly: {
          name: "Task only (max 560px)",
          styles: { width: "390px", height: "844px" },
        },
      },
    },
  },
};
export default meta;

type Story = StoryObj;

function AuthStory({
  notice,
  // Empty is what the running installation serves — the OIDC flow has not
  // shipped (§19) — so it stays the default here too. A STORY seeds providers to
  // review the federated design; the shipped app never seeds the capability
  // response. The one way to see this block on the running app is the
  // `VITE_UI_PREVIEW_OIDC` preview switch (`app/ui-preview.ts`), which overrides
  // at the render boundary and leaves the wire alone.
  oidcProviders = [],
  locale = "en",
  passwordReset = true,
}: Readonly<{
  notice?: AuthNotice;
  oidcProviders?: ReadonlyArray<{ key: string; label: string }>;
  locale?: Locale;
  passwordReset?: boolean;
}>) {
  installFetchStub({
    "GET /auth/capabilities": () =>
      jsonResponse({
        password: true,
        password_reset: passwordReset,
        oidc_providers: oidcProviders,
      }),
  });
  return (
    <StoryProviders locale={locale}>
      <AuthScreen onAuthed={() => undefined} notice={notice} />
    </StoryProviders>
  );
}

export const SignIn: Story = {
  render: () => <AuthStory />,
};

/**
 * The installation's administrator has wired SSO (§11).
 *
 * The real server serves `oidc_providers: []` until the OIDC flow ships, and the
 * component renders nothing for an empty list. Seeding it here reviews the design
 * without claiming the build can complete the flow. The same block can be put on
 * the running app for a walkthrough with `VITE_UI_PREVIEW_OIDC=1 pnpm dev` — same
 * override discipline, same inert buttons (`app/ui-preview.ts`).
 *
 * The password form is still there and still complete — it is the fallback door,
 * which is why the divider labels IT rather than the buttons above.
 */
export const WithProviders: Story = {
  render: () => (
    <AuthStory
      oidcProviders={[
        { key: "google", label: "Continue with Google" },
        { key: "microsoft", label: "Continue with Microsoft" },
      ]}
    />
  ),
};

/**
 * One provider offered, one marked **not yet available** (§11 + `app/ui-preview.ts`).
 *
 * This state exists only for design review, and the reason is structural rather
 * than a policy someone could relax: `oidc_providers[]` items are `{ key, label }`
 * with no availability field, so no server can produce a marked provider —
 * `ProviderButtons` receives the marker from the preview layer or from nothing.
 * §3.3 forbids a dead provider control on the product surface by name (Google,
 * Microsoft, SSO) and ADR-0076 keeps §3.3 load-bearing, so a story and a
 * `VITE_UI_PREVIEW_OIDC=1` build are the only two places this may be seen.
 *
 * What it reviews: the note sits INSIDE the button, so it is part of the accessible
 * name — a natively disabled button is not focusable, so a description hung off it
 * would never be reached. And it wraps to its own line, which is what keeps the two
 * buttons the same height down to 320px.
 */
export const ProviderNotYetAvailable: Story = {
  render: () => (
    <StoryProviders>
      {/* The block itself, inside the real surface frame rather than inside
          `AuthScreen`. `AuthScreen` gets the marker from
          `previewedUnavailableProviders()`, which reads a BUILD-time var no story
          can set — so the honest way to review this state is to hand the marker
          to the component that renders it. Same component, same stylesheet, real
          task measure. */}
      <AuthExperience phase="idle">
        <div className="auth-card">
          <ProviderButtons
            providers={[
              { key: "google", label: "Continue with Google" },
              { key: "microsoft", label: "Continue with Microsoft" },
            ]}
            unavailable={new Set(["microsoft"])}
            onSelect={() => undefined}
          />
        </div>
      </AuthExperience>
    </StoryProviders>
  ),
};

/**
 * A provider this frontend has never heard of, which is the normal case for a
 * self-hosted product: `oidc_providers[].key` is an open string in the contract.
 *
 * Two things are load-bearing here. The label is the INSTALLATION's own text, so
 * it can be German while the rest of the catalog is English. And the mark falls
 * back to a neutral key icon rather than the block disappearing, because a
 * working sign-in path must not be hidden for want of a logo.
 */
export const UnknownProvider: Story = {
  render: () => (
    <AuthStory
      oidcProviders={[{ key: "corp-sso", label: "Anmeldung über Werk-IT" }]}
    />
  ),
};

export const SessionExpired: Story = {
  render: () => <AuthStory notice="session-expired" />,
};

/** No self-service reset: no "Forgot password?", and a line names who can help. */
export const NoPasswordReset: Story = {
  render: () => <AuthStory passwordReset={false} />,
};

/** A reset address that arrived without its token, or was opened already. */
export const ResetLinkIncomplete: Story = {
  render: () => <AuthStory notice="reset-incomplete" />,
};

/**
 * §4: a server outage is not a wrong password. Same two-region frame, different
 * product state, and the Core reads `unavailable` — the one state that does not
 * breathe.
 */
export const ConnectionProblem: Story = {
  render: () => {
    // The screen checks the session once as it opens; Margince is still down.
    installFetchStub({
      "GET /me": () => {
        throw new TypeError("Failed to fetch");
      },
    });
    return (
      <StoryProviders>
        <AvailabilityScreen kind="connection" onRetry={() => undefined} />
      </StoryProviders>
    );
  },
};

export const InstallationUnavailable: Story = {
  render: () => (
    <StoryProviders>
      <AvailabilityScreen kind="installation" onRetry={() => undefined} />
    </StoryProviders>
  ),
};

export const SignedOut: Story = {
  render: () => <AuthStory notice="signed-out" />,
};

// The two stories below pick their width with Storybook's viewport tool, and one
// thing about that is worth knowing before trusting a picture of either: the tool
// is applied by the MANAGER, which resizes the preview iframe. These breakpoints
// are viewport media queries, so nothing inside the preview can stand in for
// that — a story opened as a bare `iframe.html`, which is how the fe-uat capture
// gate renders, gets the harness's own width and draws the WIDE layout. Review
// these two in Storybook itself, or by narrowing the browser.

/**
 * The same column on a tablet: the wordmark still in the corner, the Core and
 * its sentences over the form on the one 400px measure.
 */
export const Tablet: Story = {
  globals: { viewport: { value: "stacked" } },
  render: () => <AuthStory />,
};

/**
 * On a phone the identity region STAYS: it is the one thing this surface is
 * for, so it is never the region a narrow screen drops. What to check is that
 * the whole column still reads top to bottom with nothing clipped, and that
 * the wordmark, tighter to the corner here, stays clear of the Core's halo.
 */
export const Phone: Story = {
  globals: { viewport: { value: "taskOnly" } },
  render: () => <AuthStory />,
};

/**
 * The surface with the theme pinned dark, rather than left to the toolbar.
 *
 * Pinned because the unauthenticated surfaces also take the dark theme. The
 * theme (`lib/theme.ts`) is resolved and applied before React mounts, not by
 * the authenticated chrome. So a reader whose OS is dark gets a dark sign-in
 * page, and this rendering is the product's rather than a hypothetical.
 *
 * The Core is the part worth looking at: its halo, caustic and glass washes are
 * plain alpha over the page rather than a blend mode, because an additive glow
 * needs a dark canvas to read as light and turns to grey haze without one.
 */
export const DarkTheme: Story = {
  globals: { theme: "dark" },
  render: () => <AuthStory />,
};

/**
 * The surface in German — the A24 default locale, and the language every layout
 * rule on this screen was actually built for.
 *
 * It is a story rather than a toolbar switch because the German copy is what the
 * hard cases are made of, and none of them are visible in English: the limits
 * wrap where "Ich markiere jeden Wert, den ich geschrieben habe." is nearly twice
 * its English length, the legal line stacks because "Nutzungsbedingungen" alone is
 * 19 characters, and the typed statement's speed is derived from the string so
 * that the longer sentence still lands inside the 2000 ms budget. Reviewing only
 * the English page is reviewing the easy half.
 *
 * The provider buttons read German here for a reason that is NOT translation:
 * `oidc_providers[].label` is server-owned copy off the wire, and the client never
 * composes it. What speaks German is the ui-preview fixture standing in for a
 * German installation's server — a real installation's buttons say whatever its
 * operator configured, which is why `UnknownProvider` below keeps its own wording
 * in a story with an English catalog.
 */
export const GermanCopy: Story = {
  render: () => (
    <AuthStory
      locale="de"
      oidcProviders={[
        { key: "google", label: "Weiter mit Google" },
        { key: "microsoft", label: "Weiter mit Microsoft" },
      ]}
    />
  ),
};

// The emailed deep link, in the FRAGMENT: a fragment is never sent to a server,
// so the live single-use token cannot land in an access log or a Referer header.
// A story has to seed it before `AuthScreen`'s first render, because the screen
// reads the token in a `useState` initializer — `App.stories.tsx` seeds a hash
// route the same way.
const RESET_LINK = "#/reset-password?token=demo-reset-token";

/** The three refusals that arrive as a status, plus the one that arrives as nothing. */
type ResetFailure = 401 | 422 | 429 | "transport";

function ResetStory({ failure }: Readonly<{ failure?: ResetFailure }>) {
  globalThis.location.hash = RESET_LINK;
  const routes: RouteMap = {
    "GET /auth/capabilities": () =>
      jsonResponse({
        password: true,
        password_reset: true,
        oidc_providers: [],
      }),
  };
  if (failure !== undefined) {
    routes["POST /auth/reset-password"] = () => {
      // The transport fault is the one failure that is not a status: a rejected
      // fetch (offline, DNS, CORS) never becomes a response at all, which is
      // exactly why it used to be indistinguishable from a dead token.
      if (failure === "transport") {
        throw new TypeError("Failed to fetch");
      }
      return jsonResponse({ title: "reset refused" }, failure);
    };
  }
  // Left unregistered when the story has no failure to show, so the stub's
  // fallback answers 200 and a submit lands on the real "Password updated"
  // notice — the honest behaviour for the form at rest.
  installFetchStub(routes);
  return (
    <StoryProviders>
      <AuthScreen onAuthed={() => undefined} />
    </StoryProviders>
  );
}

async function submitNewPassword(canvasElement: HTMLElement) {
  const canvas = within(canvasElement);
  // Twelve characters is the form's minimum and the submit stays disabled below
  // it, so a shorter one would screenshot an untouched form and read as a pass.
  await userEvent.type(
    canvas.getByLabelText(englishCopy["auth.newPassword"]),
    "a decent new password",
  );
  await userEvent.click(
    canvas.getByRole("button", { name: englishCopy["auth.setNewPassword"] }),
  );
}

/**
 * The reset card at rest, which is where all four failures below start.
 *
 * It is reached by the emailed link rather than by a control on this surface, so
 * without a story the one screen a user only ever meets from their inbox is the
 * one the catalog never shows.
 */
export const ResetLink: Story = {
  render: () => <ResetStory />,
};

/**
 * 401, the ONE token verdict: the server refuses to distinguish unknown from
 * used from expired, so a token cannot be probed, which is why the copy names
 * all three.
 *
 * This is the only one of the four that may offer a new link, and the offer is
 * the point of the story — for a spent token it is the remedy, and everywhere
 * else it destroys a link that still works.
 */
export const ResetLinkSpent: Story = {
  render: () => <ResetStory failure={401} />,
  play: async ({ canvasElement }) => {
    // state: the verdict answers only a real submit, so no arg reaches it
    await submitNewPassword(canvasElement);
    await within(canvasElement).findByRole("button", {
      name: englishCopy["auth.requestNewLink"],
    });
  },
};

/**
 * 422: the PASSWORD was refused, not the link. The error belongs to the field
 * the user can act on, and no new link is offered, because the one they are
 * holding is still good.
 */
export const ResetPasswordRefused: Story = {
  render: () => <ResetStory failure={422} />,
  play: async ({ canvasElement }) => {
    // state: the verdict answers only a real submit, so no arg reaches it
    await submitNewPassword(canvasElement);
    await within(canvasElement).findByText(/the password was refused/i);
  },
};

/**
 * 429: a budget refusal, so the answer is to wait. Nothing about the link
 * changed, and it is not offered for replacement.
 */
export const ResetRateLimited: Story = {
  render: () => <ResetStory failure={429} />,
  play: async ({ canvasElement }) => {
    // state: the verdict answers only a real submit, so no arg reaches it
    await submitNewPassword(canvasElement);
    await within(canvasElement).findByText(/too many/i);
  },
};

/**
 * The fault that is neither the link's nor the user's, and the reason the other
 * three exist.
 *
 * Every reset failure used to render "That reset link is invalid, used, or
 * expired" above a "Request a new link" button. For a network blip that is false
 * twice over: the token is untouched, and the offered remedy SUPERSEDES it — so
 * a user whose request hit a bad moment was told their good link was dead and
 * then invited to destroy it. This copy says the link is still valid and offers
 * nothing but a retry.
 */
export const ResetServerFault: Story = {
  render: () => <ResetStory failure="transport" />,
  play: async ({ canvasElement }) => {
    // state: the verdict answers only a real submit, so no arg reaches it
    await submitNewPassword(canvasElement);
    await within(canvasElement).findByText(/the link is still valid/i);
  },
};

// The password step answers 202 here, so a real submit lands on the code step.
function SecondFactorStory({ refuse = false }: Readonly<{ refuse?: boolean }>) {
  const routes: RouteMap = {
    "GET /auth/capabilities": () =>
      jsonResponse({
        password: true,
        password_reset: true,
        oidc_providers: [],
      }),
    "POST /auth/login": () =>
      jsonResponse({ mfa_challenge: "demo-challenge" }, 202),
  };
  if (refuse) {
    routes["POST /auth/mfa"] = () =>
      jsonResponse({ title: "unauthorized" }, 401);
  }
  installFetchStub(routes);
  return (
    <StoryProviders>
      <AuthScreen onAuthed={() => undefined} />
    </StoryProviders>
  );
}

async function passPasswordStep(canvasElement: HTMLElement) {
  const canvas = within(canvasElement);
  await userEvent.type(canvas.getByLabelText("Email"), "ada@example.com");
  await userEvent.type(
    canvas.getByLabelText("Password"),
    "correct-horse-battery{enter}",
  );
  await canvas.findByLabelText("Code");
}

/** The code step after a correct password: one field that takes an
 * authenticator code or a recovery code, and a way back. */
export const SecondFactor: Story = {
  render: () => <SecondFactorStory />,
  play: async ({ canvasElement }) => {
    // state: the code step opens only after the password step answers
    await passPasswordStep(canvasElement);
  },
};

/** 401: a wrong code and an expired challenge are one answer, so the copy
 * offers both remedies and the field is emptied for the retry. */
export const SecondFactorRefused: Story = {
  render: () => <SecondFactorStory refuse />,
  play: async ({ canvasElement }) => {
    // state: the refusal answers only a typed code, so no arg reaches it
    await passPasswordStep(canvasElement);
    const canvas = within(canvasElement);
    await userEvent.type(canvas.getByLabelText("Code"), "000000{enter}");
    await canvas.findByText(/the code was not accepted/i);
  },
};

/** The code step on a phone, mounted on its own so the capture needs no
 * password step first. */
export const SecondFactorPhone: Story = {
  globals: { viewport: { value: "taskOnly" } },
  tags: ["uat-phone"],
  render: () => (
    <StoryProviders>
      <AuthExperience phase="idle">
        <MfaForm
          challenge="demo-challenge"
          onAuthed={() => undefined}
          onPhase={() => undefined}
          onBack={() => undefined}
        />
      </AuthExperience>
    </StoryProviders>
  ),
};
