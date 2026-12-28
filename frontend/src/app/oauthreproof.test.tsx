/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { OAuthConsent } from "../features/automations/oauthconsent";
import { stable } from "../format/collate";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { locationDouble } from "../testing/locationdouble";
import { ReauthenticationPrompt } from "./reauthprompt";

const AUTHORIZE_PARAMS = {
  response_type: "code",
  client_id: "client-1",
  redirect_uri: "https://client.example/cb",
  scope: "read",
  code_challenge: "abc123",
  code_challenge_method: "S256",
  resource: "https://margince.example/mcp",
  state: "night-state",
};

describe("OAuthConsent after a stale sign-in refusal", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("asks for a new proof, then re-enters authorize for a fresh nonce", async () => {
    const assign = vi.fn<(url: string) => void>();
    const refused = new URLSearchParams({
      ...AUTHORIZE_PARAMS,
      error: "recent_sign_in_required",
    });
    vi.stubGlobal(
      "location",
      locationDouble({ hash: `#/oauth-consent?${refused}`, assign }),
    );
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(null, { status: 204 })),
    );
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <OAuthConsent />
          <ReauthenticationPrompt />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    const user = userEvent.setup();

    expect(
      screen.queryByRole("button", { name: /authorize/i }),
    ).not.toBeInTheDocument();
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["consent.reproveAction"],
      }),
    );
    await user.type(
      await screen.findByLabelText(englishCopy["password.current"], {
        exact: false,
        selector: "input",
      }),
      "a password",
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["reauth.confirm"] }),
    );

    await waitFor(() => expect(assign).toHaveBeenCalledTimes(1));
    const target = new URL(
      String(assign.mock.calls[0]?.[0]),
      "https://test.local",
    );
    expect(target.pathname).toBe("/oauth/authorize");
    expect([...target.searchParams.keys()].sort(stable)).toEqual(
      Object.keys(AUTHORIZE_PARAMS).sort(stable),
    );
  });
});
