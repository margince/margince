import { stepBackOutOf, steppedBackOutOf } from "./historydepth";
import {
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

const lastListOrder = new Map<Screen, readonly string[]>();

/**
 * Note the address the reader is at, if it is a list.
 *
 * The Ask dialog's dials are dropped. They stand over whatever list is open,
 * and a way back must not reopen a question the reader closed.
 */
export function rememberListAddress(hash: string): void {
  const route = parseHash(hash);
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
  lastListOrder.clear();
}

/** Note the records a list drew, by their addresses, in the order it drew them. */
export function rememberListOrder(hrefs: readonly string[]): void {
  const drawn = new Map<Screen, string[]>();
  for (const href of hrefs) {
    const { screen, id } = parseHash(href);
    if (id !== undefined) {
      drawn.set(screen, [...(drawn.get(screen) ?? []), id]);
    }
  }
  for (const [screen, ids] of drawn) {
    lastListOrder.set(screen, ids);
  }
}

/** The record `step` away from `record` in the list that last drew it: none
 *  past either end, or for a record no list drew. */
export function neighbourRecord(
  record: Route,
  step: 1 | -1,
): Route | undefined {
  const ids = lastListOrder.get(record.screen) ?? [];
  const at = record.id === undefined ? -1 : ids.indexOf(record.id);
  const id = at < 0 ? undefined : ids[at + step];
  return id === undefined ? undefined : { screen: record.screen, id };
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
 * filter and scroll. With none of ours behind, go to `parent`: the record's
 * list, unless the page names another.
 */
export function leaveRecord(
  record: Route,
  parent = listAddress(record.screen),
): void {
  stepBackOutOf(onRecord(record), () => {
    globalThis.location.hash = parent;
  });
}

/**
 * Whether the bar has already left `record` the way `leaveRecord` would: just
 * behind it, or on its parent. A bar still on the record has left nothing.
 */
export function leftRecord(
  record: Route,
  bar: string,
  parent = listAddress(record.screen),
): boolean {
  return (
    !isOnRecord(record, bar) &&
    (steppedBackOutOf(onRecord(record)) || samePage(bar, parent))
  );
}

/** Close a list's create form onto the list, replacing the form's address so
 *  Back from the list does not open the form again. */
export function leaveCreateForm(
  screen: Screen,
  { navigateReplacing }: AddressWriters,
): void {
  const here = parseHash(globalThis.location.hash);
  if (here.screen !== screen || here.id === undefined) {
    return;
  }
  const list = listAddress(screen);
  navigateReplacing(parseHash(list), parseParams(list));
}
