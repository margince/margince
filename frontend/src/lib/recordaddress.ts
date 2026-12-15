// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { bookingSlugFromPath, isShareableBookingSlug } from "./bookingaddress";
import { EXTENSION_SCREEN } from "./extensionscreen";
import { opensElsewhere } from "./linkclick";

const IDENTIFIER =
  "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}";
const RECORD = new RegExp(
  `^#/(deals|companies|contacts)/(${IDENTIFIER})(?:[/?]|$)`,
);
const RECORD_PATH = new RegExp(
  `^/r/(deals|companies|contacts)/(${IDENTIFIER})$`,
);

/**
 * Whether a pathname is one this module publishes or restores: a record, a
 * booking page, the consent screen or the embed path.
 *
 * Exported so the served-path check reads this notion rather than keeping a
 * second copy. Two copies disagree the first time one gains an address.
 */
export function namesAnAppAddress(pathname: string): boolean {
  return (
    isMirroredPath(pathname) ||
    pathname === CONSENT_PATH ||
    pathname === EMBED_PATH
  );
}

export function appHref(href: string): string;
export function appHref(href: string | undefined): string | undefined;
export function appHref(href: string | undefined): string | undefined {
  if (!href) return href;
  const hash = href.startsWith("/#/") ? href.slice(1) : href;
  if (!hash.startsWith("#/")) return href;
  return `${linkPath(hash)}${hash}`;
}

const BOOKING = /^#\/book\/([^/?]+)(?:[/?]|$)/;

// The server-visible path a link carries, so a preview fetcher that never sees
// the fragment can name its record card.
function linkPath(hash: string): string {
  const record = RECORD.exec(hash);
  if (record) return `/r/${record[1]}/${record[2]}`;
  return barPath(hash);
}

// The path the address bar keeps: a host's public booking page, or the root.
// A record is named once, by its fragment; its card path is for links. Any
// other booking id maps to the root, so a guest's token never leaves the
// fragment.
function barPath(hash: string): string {
  const booking = BOOKING.exec(hash);
  if (booking && isShareableBookingSlug(booking[1]))
    return `/book/${booking[1]}`;
  return "/";
}

function isMirroredPath(pathname: string): boolean {
  return (
    pathname === "/" ||
    RECORD_PATH.test(pathname) ||
    bookingSlugFromPath(pathname) !== null
  );
}

type LinkPress = Readonly<{
  button: number;
  metaKey: boolean;
  ctrlKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
  defaultPrevented: boolean;
  currentTarget: HTMLAnchorElement;
  preventDefault: () => void;
}>;

export function followAppLink(event: LinkPress): void {
  const link = event.currentTarget;
  if (
    event.defaultPrevented ||
    event.button !== 0 ||
    opensElsewhere(event) ||
    link.hasAttribute("download") ||
    (link.target && link.target !== "_self")
  )
    return;
  if (
    link.origin !== location.origin ||
    !link.hash.startsWith("#/") ||
    !isMirroredPath(link.pathname)
  )
    return;
  event.preventDefault();
  location.hash = link.hash;
}

// A browser can enter the app directly at the card path a preview fetcher reads.
// The bar then names the record once, in its fragment.
export function restoreRecordAddress(): void {
  const record = RECORD_PATH.exec(location.pathname);
  if (record) {
    const hash = location.hash || `#/${record[1]}/${record[2]}`;
    history.replaceState(history.state, "", `/${location.search}${hash}`);
    return;
  }
  if (location.hash) return;
  const slug = bookingSlugFromPath(location.pathname);
  if (slug)
    history.replaceState(
      history.state,
      "",
      `/book/${slug}${location.search}#/book/${slug}`,
    );
}

/** The consent screen's own path, which nginx serves without COOP same-origin. */
export const CONSENT_PATH = "/consent";
const CONSENT_ROUTE = /^#\/oauth-consent(?:[/?]|$)/;

/** True on the OAuth consent screen, where a popup's opener must survive. */
export function isConsentAddress(pathname: string, hash: string): boolean {
  return pathname === CONSENT_PATH && CONSENT_ROUTE.test(hash);
}

/**
 * The path nginx serves to the frames an operator allows, such as a browser
 * extension's panel. Only a unit's screen is shown there.
 */
export const EMBED_PATH = "/embed/";
const EMBED_ROUTE = new RegExp(`^#/${EXTENSION_SCREEN}/[^/?]+(?:[/?]|$)`);

/** True when the app is a unit's screen inside an allowed frame. */
export function isEmbedAddress(pathname: string, hash: string): boolean {
  return pathname === EMBED_PATH && EMBED_ROUTE.test(hash);
}

// Keep the bar's path to the one the hash router needs. Back or Forward can
// still reach an entry at a record's card path, and it moves to the root here.
export function publishRecordAddress(): void {
  const { pathname, search, hash } = globalThis.location;
  // Any other screen here would leave a window handle open to whoever opened it,
  // or put a core screen in a frame. So it reloads at the root, under the app's
  // own policy.
  if (
    (pathname === CONSENT_PATH && !CONSENT_ROUTE.test(hash)) ||
    (pathname === EMBED_PATH && !EMBED_ROUTE.test(hash))
  ) {
    globalThis.location.replace(`/${search}${hash}`);
    return;
  }
  if (
    pathname !== "/" &&
    !pathname.startsWith("/r/") &&
    !pathname.startsWith("/book/")
  )
    return;
  const next = barPath(hash);
  if (pathname !== next)
    history.replaceState(history.state, "", `${next}${search}${hash}`);
}
