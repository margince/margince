/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import {
  appHref,
  CONSENT_PATH,
  EMBED_PATH,
  followAppLink,
  isEmbedAddress,
  publishRecordAddress,
} from "./recordaddress";
import { useRoute } from "./router";

const DEAL = "01a00000-0000-7000-8000-000000000001";
const CONTACT = "01a00000-0000-7000-8000-000000000002";
const COMPANY = "01a00000-0000-7000-8000-000000000003";

afterEach(() => {
  cleanup();
  history.replaceState(null, "", "/");
});

// The bar names a record once, in its fragment. Its card path is for the
// links a preview fetcher reads, never for the address the reader sees.
it("keeps a record address at the root without losing its view or history state", () => {
  const state = { scrollEntry: "kept" };
  history.replaceState(state, "", `/#/deals/${DEAL}?from=worklist`);
  const view = renderHook(useRoute);
  expect(view.result.current).toMatchObject({ screen: "deals", id: DEAL });
  expect(location.pathname).toBe("/");
  expect(location.hash).toBe(`#/deals/${DEAL}?from=worklist`);
  expect(history.state).toMatchObject(state);
});

it("moves a pasted card link to the root, keeping its query, fragment and history state", () => {
  const state = { scrollEntry: "kept" };
  history.replaceState(
    state,
    "",
    `/r/companies/${COMPANY}?utm=chat#/companies/${COMPANY}/contacts`,
  );
  const view = renderHook(useRoute);
  expect(view.result.current).toMatchObject({
    screen: "companies",
    id: COMPANY,
  });
  expect(location.pathname).toBe("/");
  expect(location.search).toBe("?utm=chat");
  expect(location.hash).toBe(`#/companies/${COMPANY}/contacts`);
  expect(history.state).toMatchObject(state);
});

it("opens a record from a list link without putting its card path in the bar", () => {
  history.replaceState(null, "", "/#/contacts");
  const view = renderHook(useRoute);
  const link = document.createElement("a");
  link.href = appHref(`#/contacts/${CONTACT}`);
  document.body.append(link);
  const preventDefault = vi.fn();
  act(() => {
    followAppLink({
      button: 0,
      metaKey: false,
      ctrlKey: false,
      altKey: false,
      shiftKey: false,
      defaultPrevented: false,
      currentTarget: link,
      preventDefault,
    });
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  link.remove();
  expect(preventDefault).toHaveBeenCalled();
  expect(view.result.current).toMatchObject({
    screen: "contacts",
    id: CONTACT,
  });
  expect(location.pathname).toBe("/");
  expect(location.hash).toBe(`#/contacts/${CONTACT}`);
});

it("keeps the bar at the root when a hash link opens another record or leaves it", () => {
  history.replaceState(null, "", `/#/deals/${DEAL}`);
  const view = renderHook(useRoute);
  act(() => {
    location.hash = `#/contacts/${CONTACT}`;
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  expect(view.result.current).toMatchObject({
    screen: "contacts",
    id: CONTACT,
  });
  expect(location.pathname).toBe("/");
  act(() => {
    location.hash = "#/home";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  expect(view.result.current.screen).toBe("home");
  expect(location.pathname).toBe("/");
});

it("publishes no record path for a list, malformed identifier or credential screen", () => {
  for (const hash of [
    "#/deals",
    "#/companies/not-an-id",
    "#/reset-password?token=secret",
  ]) {
    history.replaceState(null, "", `/${hash}`);
    const view = renderHook(useRoute);
    expect(location.pathname).toBe("/");
    view.unmount();
  }
});

it("gives native record links the same public destination without changing other routes", () => {
  expect(appHref(`#/deals/${DEAL}`)).toBe(`/r/deals/${DEAL}#/deals/${DEAL}`);
  expect(appHref("#/settings/account")).toBe("/#/settings/account");
});

it("restores a bare record address at the root without overwriting another hash", () => {
  history.replaceState(null, "", `/r/deals/${DEAL}`);
  const view = renderHook(useRoute);
  expect(view.result.current).toMatchObject({ screen: "deals", id: DEAL });
  expect(location.pathname).toBe("/");
  expect(location.hash).toBe(`#/deals/${DEAL}`);
  view.unmount();
  history.replaceState(null, "", `/r/deals/${DEAL}#/home`);
  const home = renderHook(useRoute);
  expect(home.result.current.screen).toBe("home");
  expect(location.pathname).toBe("/");
});

const SLUG = "Ab3_x-9QrStUvWxYz0123456789abcd";

it("opens a booking page entered at its /book/ path, with or without a trailing slash", () => {
  for (const path of [`/book/${SLUG}`, `/book/${SLUG}/`]) {
    history.replaceState(null, "", path);
    const view = renderHook(useRoute);
    expect(view.result.current).toEqual({ screen: "book", id: SLUG });
    expect(location.pathname).toBe(`/book/${SLUG}`);
    view.unmount();
  }
});

it("keeps a booking slug's case and reads a percent-encoded path as nginx does", () => {
  history.replaceState(null, "", "/book/%41bC");
  const view = renderHook(useRoute);
  expect(view.result.current).toEqual({ screen: "book", id: "AbC" });
  expect(location.pathname).toBe("/book/AbC");
});

it("gives a legacy /#/book/ link the path a preview fetcher reads", () => {
  history.replaceState(null, "", `/#/book/${SLUG}`);
  const view = renderHook(useRoute);
  expect(view.result.current).toEqual({ screen: "book", id: SLUG });
  expect(location.pathname).toBe(`/book/${SLUG}`);
});

it("never puts a guest token or a host control into the server-visible path", () => {
  for (const id of [
    "manage-private-token",
    "proposal-private-token",
    "meeting-01a00000-0000-7000-8000-000000000001",
    "contact-01a00000-0000-7000-8000-000000000002",
    "preview",
    "contact",
  ]) {
    history.replaceState(null, "", `/#/book/${id}`);
    const view = renderHook(useRoute);
    expect(location.pathname, id).toBe("/");
    view.unmount();
    history.replaceState(null, "", `/book/${id}`);
    const typed = renderHook(useRoute);
    expect(location.pathname, id).toBe("/");
    expect(location.hash, id).toBe("");
    typed.unmount();
  }
});

it("moves to the root path when a booking leads to the guest's private management link", () => {
  history.replaceState(null, "", `/book/${SLUG}`);
  const view = renderHook(useRoute);
  act(() => {
    location.hash = "#/book/manage-private-token";
    window.dispatchEvent(new HashChangeEvent("hashchange"));
  });
  expect(view.result.current).toEqual({
    screen: "book",
    id: "manage-private-token",
  });
  expect(location.pathname).toBe("/");
});

// The consent path is served with the opener left in place, for a client's
// popup. Any other screen there reloads at the root under the app's policy.
it.each([
  ["#/home", "/#/home"],
  ["", "/"],
  ["#/oauth-consentx", "/#/oauth-consentx"],
])("reloads %s at the root when it opens on the consent path", (hash, to) => {
  const replace = vi.fn();
  vi.stubGlobal("location", {
    pathname: CONSENT_PATH,
    search: "",
    hash,
    replace,
  });
  try {
    publishRecordAddress();
  } finally {
    vi.unstubAllGlobals();
  }
  expect(replace).toHaveBeenCalledWith(to);
});

it("keeps the consent screen on its own path", () => {
  const replace = vi.fn();
  for (const hash of ["#/oauth-consent", "#/oauth-consent?client_id=c1"]) {
    vi.stubGlobal("location", {
      pathname: CONSENT_PATH,
      search: "",
      hash,
      replace,
    });
    try {
      publishRecordAddress();
    } finally {
      vi.unstubAllGlobals();
    }
  }
  expect(replace).not.toHaveBeenCalled();
});

// Another origin may frame the embed path, so a core screen opened there
// reloads at the root, where the app's own policy refuses every frame.
it.each([
  ["#/home", "/#/home"],
  ["", "/"],
  ["#/settings/ext", "/#/settings/ext"],
  ["#/extension", "/#/extension"],
  [`#/contacts/${CONTACT}`, `/#/contacts/${CONTACT}`],
])("reloads %s at the root when it opens on the embed path", (hash, to) => {
  const replace = vi.fn();
  vi.stubGlobal("location", {
    pathname: EMBED_PATH,
    search: "",
    hash,
    replace,
  });
  try {
    publishRecordAddress();
  } finally {
    vi.unstubAllGlobals();
  }
  expect(replace).toHaveBeenCalledWith(to);
});

it("keeps a unit's screen on the embed path, and only there", () => {
  const replace = vi.fn();
  for (const hash of ["#/ext/linkedin", "#/ext/openchannel?tab=a"]) {
    vi.stubGlobal("location", {
      pathname: EMBED_PATH,
      search: "",
      hash,
      replace,
    });
    try {
      publishRecordAddress();
    } finally {
      vi.unstubAllGlobals();
    }
    expect(isEmbedAddress(EMBED_PATH, hash), hash).toBe(true);
    expect(isEmbedAddress("/", hash), hash).toBe(false);
  }
  expect(replace).not.toHaveBeenCalled();
});
