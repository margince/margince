import { useSyncExternalStore } from "react";
import { CREATE_PAGE_DIALS } from "./createpage";
import {
  depthBackOutOf,
  hashAt,
  stepBackOutOf,
  steppedBackOutOf,
  traverseOr,
} from "./historydepth";
import {
  navigateReplacing,
  parseHash,
  type Route,
  routeHash,
  type Screen,
  samePage,
} from "./router";
import {
  type AddressWriters,
  GLOBAL_DIALS,
  hashWithParams,
  parseParams,
} from "./urlstate";

// The address each list screen last stood at in this page load, filter
// included. Memory, not storage: after a reload the parent is the plain list.
const lastListAddress = new Map<Screen, string>();

type Walk = Readonly<{ screen: Screen; ids: readonly string[] }>;

let drawn:
  | Readonly<{ address: string; ids: ReadonlyMap<Screen, readonly string[]> }>
  | undefined;
let standing: Readonly<{ address: string; route: Route }> | undefined;
let stepping: string | undefined;
let walk: Walk | undefined;
let walkVersion = 0;
const walkWatchers = new Set<() => void>();

function setWalk(next: Walk | undefined): void {
  if (next === walk) {
    return;
  }
  walk = next;
  walkVersion += 1;
  for (const watcher of walkWatchers) {
    watcher();
  }
}

/**
 * Note the address the reader is at. A list's is the way back to it, and a
 * record opened from that list walks the order it drew.
 *
 * The Ask dialog's dials are dropped. They stand over whatever list is open,
 * and a way back must not reopen a question the reader closed.
 */
export function rememberListAddress(hash: string): void {
  const route = parseHash(hash);
  enterAddress(route, hash);
  if (route.id !== undefined) {
    return;
  }
  const dials = new Map(parseParams(hash));
  for (const key of GLOBAL_DIALS) {
    dials.delete(key);
  }
  lastListAddress.set(route.screen, hashWithParams(routeHash(route), dials));
}

/**
 * Forget every remembered list, the way a reload does.
 *
 * The map above is page-load memory, and a test file is one page load for every
 * case in it. Without this, a case that leaves a narrowed list hands the next
 * one a parent it never visited. A record opened cold leads back to someone
 * else's filter.
 */
export function forgetListAddresses(): void {
  lastListAddress.clear();
  drawn = undefined;
  standing = undefined;
  setWalk(undefined);
}

/** Note the records a list screen drew at `address`, in the order it drew
 *  them. A list drawn on a record page starts no walk. */
export function rememberListOrder(
  address: string,
  hrefs: readonly string[],
): void {
  if (parseHash(address).id !== undefined) {
    return;
  }
  const ids = new Map<Screen, string[]>();
  for (const href of hrefs) {
    const { screen, id } = parseHash(href);
    if (id !== undefined) {
      ids.set(screen, [...(ids.get(screen) ?? []), id]);
    }
  }
  drawn = { address, ids };
}

/**
 * The walk a record arrives with. Only a record opened from the list the
 * reader stood on starts one; a step or another tab of a walked record keeps it.
 */
function walkOnto(route: Route, from: typeof standing): Walk | undefined {
  const id = route.id;
  if (id === undefined || from === undefined) {
    return undefined;
  }
  const before = from.route;
  if (before.id !== undefined) {
    const keeps =
      walk?.screen === route.screen &&
      (before.id === id || stepping === id) &&
      walk.ids.includes(id);
    return keeps ? walk : undefined;
  }
  const ids =
    drawn?.address === from.address ? drawn.ids.get(route.screen) : undefined;
  return ids?.includes(id) ? { screen: route.screen, ids } : undefined;
}

function enterAddress(route: Route, hash: string): void {
  setWalk(walkOnto(route, standing));
  standing = { address: hash, route };
  stepping = undefined;
}

/** The record `step` away from `record` in the list it was opened from: none
 *  past either end, or for a record opened any other way. */
export function neighbourRecord(
  record: Route,
  step: 1 | -1,
): Route | undefined {
  const ids = walk?.screen === record.screen ? walk.ids : [];
  const at = record.id === undefined ? -1 : ids.indexOf(record.id);
  const id = at < 0 ? undefined : ids[at + step];
  return id === undefined ? undefined : { screen: record.screen, id };
}

/** `neighbourRecord`, read again whenever the reader's walk changes. */
export function useNeighbourRecord(
  record: Route,
  step: 1 | -1,
): Route | undefined {
  useSyncExternalStore(watchWalk, () => walkVersion);
  return neighbourRecord(record, step);
}

function watchWalk(watcher: () => void): () => void {
  walkWatchers.add(watcher);
  return () => {
    walkWatchers.delete(watcher);
  };
}

/** Go to a neighbour in place, so Back still leads to the list. */
export function stepToRecord(record: Route): void {
  stepping = record.id;
  navigateReplacing(record);
}

/** The list a record of `screen` leads back to, narrowed as the reader left it. */
export function listAddress(screen: Screen): string {
  return lastListAddress.get(screen) ?? routeHash({ screen });
}

/** Whether `hash` is on `record`, whichever tab and dials it has open. */
export function isOnRecord(record: Route, hash: string): boolean {
  const route = parseHash(hash);
  return route.screen === record.screen && route.id === record.id;
}

const onRecord = (record: Route) => (hash: string) => isOnRecord(record, hash);

/**
 * Leave a record for the screen before it, which history restores with its
 * filter and scroll. With none of ours behind, go to the record's list.
 */
export function leaveRecord(record: Route): void {
  stepBackOutOf(onRecord(record), () => {
    globalThis.location.hash = listAddress(record.screen);
  });
}

/**
 * Whether the bar has already left `record` the way `leaveRecord` would: just
 * behind it, or on its list. A bar still on the record has left nothing.
 */
export function leftRecord(record: Route, bar: string): boolean {
  return (
    !isOnRecord(record, bar) &&
    (steppedBackOutOf(onRecord(record)) ||
      samePage(bar, listAddress(record.screen)))
  );
}

/**
 * The list a reserved page stands over. A page opened from its list carries
 * that list's dials; one opened without any leads back to the list remembered.
 */
function listUnderPage(screen: Screen, hash: string): string {
  const dials = new Map(parseParams(hash));
  for (const key of [...GLOBAL_DIALS, ...CREATE_PAGE_DIALS]) {
    dials.delete(key);
  }
  return dials.size === 0
    ? listAddress(screen)
    : hashWithParams(routeHash({ screen }), dials);
}

/**
 * Put a list's reserved page, its create form or its import drawer, back on
 * the list at once. The page's address is replaced, so Back does not reopen it.
 */
export function replaceReservedPage(
  screen: Screen,
  { navigateReplacing }: AddressWriters,
): void {
  const hash = globalThis.location.hash;
  const here = parseHash(hash);
  if (here.screen !== screen || here.id === undefined) {
    return;
  }
  const list = listUnderPage(screen, hash);
  navigateReplacing(parseHash(list), parseParams(list));
}

/**
 * Close a list's reserved page on the reader's own ask. With its list just
 * behind, step back to it; otherwise replace the page's address. The step lands
 * a task later, so a close followed by a navigation must replace instead.
 */
export function leaveReservedPage(
  screen: Screen,
  writers: AddressWriters,
): void {
  const here = parseHash(globalThis.location.hash);
  if (here.screen !== screen || here.id === undefined) {
    return;
  }
  const behind = depthBackOutOf(onRecord(here));
  const behindHash = behind === undefined ? undefined : hashAt(behind);
  if (behind !== undefined && behindHash !== undefined) {
    const before = parseHash(behindHash);
    if (before.screen === screen && before.id === undefined) {
      traverseOr(behind, () => replaceReservedPage(screen, writers));
      return;
    }
  }
  replaceReservedPage(screen, writers);
}
