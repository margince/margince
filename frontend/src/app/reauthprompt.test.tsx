/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "../api/client";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import {
  onLeavingToProve,
  onReauthentication,
  reauthenticate,
} from "../lib/reauthentication";
import { ReauthenticationPrompt } from "./reauthprompt";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function problem(status: number, code: string): Response {
  return new Response(JSON.stringify({ code, detail: code }), {
    status,
    headers: { "content-type": "application/problem+json" },
  });
}

function answering(...answers: Response[]) {
  const sent: { url: string; body: string }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      sent.push({ url: request.url, body: await request.text() });
      const next = answers.shift();
      if (next === undefined) throw new Error(`unexpected ${request.url}`);
      return next;
    }),
  );
  return sent;
}

const passport = { label: "night agent", scopes: ["read" as const] };

describe("an admin act refused for an old sign-in", () => {
  it("is sent once more after the member proves who they are", async () => {
    const sent = answering(
      problem(403, "recent_sign_in_required"),
      new Response(JSON.stringify({ token: "t" }), { status: 201 }),
    );
    const stop = onReauthentication(async () => true);
    const { response } = await api.POST("/passports", { body: passport });
    stop();

    expect(response.status).toBe(201);
    expect(sent).toHaveLength(2);
    expect(sent[1]?.body).toBe(sent[0]?.body);
  });

  it("stays refused when the member cancels the prompt", async () => {
    const sent = answering(problem(403, "recent_sign_in_required"));
    const stop = onReauthentication(async () => false);
    const { response } = await api.POST("/passports", { body: passport });
    stop();

    expect(response.status).toBe(403);
    expect(sent).toHaveLength(1);
  });

  it("is not sent again for any other refusal", async () => {
    const sent = answering(problem(403, "permission_denied"));
    const prompt = vi.fn(async () => true);
    const stop = onReauthentication(prompt);
    const { response } = await api.POST("/passports", { body: passport });
    stop();

    expect(response.status).toBe(403);
    expect(prompt).not.toHaveBeenCalled();
    expect(sent).toHaveLength(1);
  });
});

describe("the prompt", () => {
  it("names a wrong password and proves on the right one", async () => {
    const sent = answering(
      problem(403, "recent_sign_in_required"),
      problem(401, "current_password_invalid"),
      new Response(null, { status: 204 }),
      new Response(JSON.stringify({ token: "t" }), { status: 201 }),
    );
    render(
      <LocaleProvider initial="en">
        <ReauthenticationPrompt />
      </LocaleProvider>,
    );
    const minting = api.POST("/passports", { body: passport });

    const field = await screen.findByLabelText(en["password.current"], {
      exact: false,
    });
    fireEvent.change(field, { target: { value: "wrong" } });
    fireEvent.click(screen.getByRole("button", { name: en["reauth.confirm"] }));
    expect(await screen.findByText(en["password.currentWrong"])).toBeTruthy();

    fireEvent.change(field, { target: { value: "right" } });
    fireEvent.click(screen.getByRole("button", { name: en["reauth.confirm"] }));
    const { response } = await minting;

    expect(response.status).toBe(201);
    expect(sent.map((call) => new URL(call.url).pathname)).toEqual([
      "/v1/passports",
      "/v1/auth/reauthenticate",
      "/v1/auth/reauthenticate",
      "/v1/passports",
    ]);
    expect(JSON.parse(sent[2]?.body ?? "")).toEqual({ password: "right" });
  });

  it("leaves its question unanswered when it goes away, so the next one asks again", async () => {
    const prompt = (
      <LocaleProvider initial="en">
        <ReauthenticationPrompt />
      </LocaleProvider>
    );
    const { unmount } = render(prompt);
    const first = reauthenticate();
    await screen.findByLabelText(en["password.current"], { exact: false });
    unmount();
    expect(await first).toBe(false);

    render(prompt);
    void reauthenticate();
    expect(
      await screen.findByLabelText(en["password.current"], { exact: false }),
    ).toBeTruthy();
  });

  it("says that confirming retries the action, and cancelling gives it up", async () => {
    render(
      <LocaleProvider initial="en">
        <ReauthenticationPrompt />
      </LocaleProvider>,
    );
    const asked = reauthenticate();

    expect(await screen.findByText(en["reauth.body"])).toBeTruthy();
    expect(screen.queryByText(/needs a recent sign-in/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: en["create.cancel"] }));

    expect(await asked).toBe(false);
  });

  it("sends a member who came through a provider back to it, without a password", async () => {
    const assign = vi.fn();
    vi.stubGlobal("location", { hash: "#/home", pathname: "/", assign });
    const keep = vi.fn();
    render(
      <LocaleProvider initial="en">
        <ReauthenticationPrompt
          providers={[{ key: "google", label: "Continue with Google" }]}
        />
      </LocaleProvider>,
    );
    const release = onLeavingToProve(keep);
    void reauthenticate();

    fireEvent.click(
      await screen.findByRole("button", { name: "Continue with Google" }),
    );
    release();
    expect(screen.queryByLabelText(en["password.current"])).toBeNull();
    expect(keep).toHaveBeenCalledOnce();
    expect(assign).toHaveBeenCalledWith("/v1/auth/oidc/google/start");
  });

  it("says when the change has to be made again after the provider", async () => {
    render(
      <LocaleProvider initial="en">
        <ReauthenticationPrompt
          providers={[{ key: "google", label: "Continue with Google" }]}
        />
      </LocaleProvider>,
    );
    void reauthenticate();
    expect(await screen.findByText(en["reauth.providerRepeats"])).toBeTruthy();
    fireEvent.click(
      screen.getByRole("button", { name: en["reauth.usePassword"] }),
    );
    expect(
      await screen.findByLabelText(en["password.current"], { exact: false }),
    ).toBeTruthy();
  });
});
