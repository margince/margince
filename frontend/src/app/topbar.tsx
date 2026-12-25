import { type RefObject, Suspense, useEffect, useId, useRef } from "react";
import { AppLink } from "../design-system/applink";
import { Button, Kbd } from "../design-system/atoms";
import { SilentCardBoundary } from "../design-system/cardboundary";
import { IconAction } from "../design-system/iconaction";
import { ArrowLeft, ListChecks, Search, X } from "../design-system/icons";
import { worklistReturnHref } from "../features/worklist/worklist.return";
import { useT } from "../i18n";
import { lazy } from "../i18n/lazy";
import { screenEnabled, useHiddenCoreFeatures } from "../lib/corefeatures";
import { stepBackOutOf } from "../lib/historydepth";
import { useFirstScreenSettled } from "../lib/journeymarks";
import { ariaKeyShortcuts, binding, shortcutCaps } from "../lib/keymap";
import {
  isOnRecord,
  leaveRecord,
  leftRecord,
  rememberListAddress,
  stepToRecord,
  useNeighbourRecord,
} from "../lib/listreturn";
import {
  navigate,
  navigateReplacing,
  type Route,
  routeHash,
  samePage,
  useHash,
} from "../lib/router";
import { searchedTerm } from "../lib/searchkinds";
import { useShortcutHandler } from "../lib/shortcuts";
import { useUrlParams } from "../lib/urlstate";
import { usePhoneViewport } from "../lib/viewport";
import { WORKLIST_VIEW_PARAM } from "../lib/worklistrouting";
import { AccountMenu } from "./account";
import { recordKindOf, underSettings } from "./nav";
import { NotificationBell } from "./notificationbell";
import { ONBOARDING_ENTRY } from "./onboarding-gate";
import { OutboxButton } from "./outboxbutton";
import { useHomeLinkLabel, WorkspaceChip } from "./shellrail";
import "./topbar.css";

const SetupReminder = lazy(
  async () => ({ default: (await import("./setup-reminder")).SetupReminder }),
  "essential",
  SilentCardBoundary,
);

// The top bar: the one strip that is true of the whole session rather than of
// the page under it. The search leads; what is waiting and who is signed in
// stand at the end. The page's own name scrolls with the document it names.

// A record stands below its list. An id that names no record (a settings tab,
// a list's create form) is still the screen. The back control leads to that list.
function belowList(route: Route): boolean {
  return Boolean(recordKindOf(route) && route.id);
}

// A bar still on the record leaves it. A bar that already left it as Back
// would is let finish; a pending move anywhere else, Back undoes.
function goBack(onScreen: Route, bar: string): void {
  if (isOnRecord(onScreen, bar)) {
    // Read off the address, not history, so a reload keeps the way back.
    const worklist = worklistReturnHref(bar);
    if (worklist) {
      globalThis.location.hash = worklist;
    } else {
      leaveRecord(onScreen);
    }
    return;
  }
  if (leftRecord(onScreen, bar)) return;
  stepBackOutOf(
    (hash) => samePage(hash, bar),
    () => navigateReplacing(onScreen),
  );
}

/** J and K on a record opened from a list: its next and previous record there.
 *  Bound only while that neighbour exists, so J otherwise reaches a list on the page. */
function useRecordSteps(route: Route): void {
  const next = useNeighbourRecord(route, 1);
  const previous = useNeighbourRecord(route, -1);
  useShortcutHandler(
    "record.next",
    () => next && stepToRecord(next),
    next !== undefined,
  );
  useShortcutHandler(
    "record.previous",
    () => previous && stepToRecord(previous),
    previous !== undefined,
  );
}

/**
 * The search affordance. A button styled as a field that opens the command
 * palette, as ⌘K does (AC-shell-7: one search affordance). Narrow, it drops to
 * its glyph and never leaves the bar: on touch there is no ⌘K.
 *
 * On the results screen it is that screen's field. It shows the term and
 * opens the palette holding it; a cross beside it starts a new search.
 */
export function TopBarSearch({
  onOpenSearch,
  buttonRef,
  term = "",
}: Readonly<{
  onOpenSearch: (seed?: string) => void;
  buttonRef: RefObject<HTMLButtonElement | null>;
  term?: string;
}>) {
  const t = useT();
  const label = term || t("shell.searchEverything");
  return (
    <div
      className={
        term ? "topbar-searchslot topbar-searchslot-term" : "topbar-searchslot"
      }
    >
      <button
        ref={buttonRef}
        type="button"
        className="topbar-search"
        // Named by its printed words alone; the caps reach a screen reader as
        // the shortcut they are, never as part of the name.
        aria-label={term ? t("shell.changeSearch", { q: term }) : undefined}
        aria-keyshortcuts={ariaKeyShortcuts(binding("search").keys)}
        onClick={() => onOpenSearch(term)}
      >
        <Search size={16} strokeWidth={1.8} aria-hidden />
        <span className="topbar-searchlabel">{label}</span>
        {/* One cap per KEY, which is how a keyboard shortcut is read: "⌘ then K",
            not the four-character string "⌘K" in one box. The caps come from the
            keymap the dispatcher reads, so the cap cannot name another key. */}
        <span className="topbar-keys" aria-hidden>
          {shortcutCaps("search", t).map((cap) => (
            <Kbd key={cap}>{cap}</Kbd>
          ))}
        </span>
      </button>
      {term && (
        <span className="topbar-searchclear">
          <IconAction
            label={t("shell.newSearch")}
            icon={<X />}
            onClick={() => onOpenSearch()}
          />
        </span>
      )}
    </div>
  );
}

/** The company's mark leading home, on a phone where the rail is a bar. */
function TopBarHome() {
  const label = useHomeLinkLabel();
  const chipId = useId();
  const labelId = useId();
  // WCAG 2.5.3: the name starts with whatever the chip prints, read off the chip.
  return (
    <AppLink
      className="topbar-home"
      href="#/home"
      aria-labelledby={`${chipId} ${labelId}`}
    >
      <WorkspaceChip id={chipId} />
      <span id={labelId} hidden>
        {label}
      </span>
    </AppLink>
  );
}

const FOCUS_DIALS = new Map([[WORKLIST_VIEW_PARAM, "focus"]]);

/** Home hosts the drawer, and openQueue keeps Home as it stands under it. Elsewhere
 *  the rail's Worklist route opens it, so this page's dials stay off Home. */
function openWorklistFocus(onHome: boolean): void {
  const viaRoute = () => navigate({ screen: "worklist" }, FOCUS_DIALS);
  if (!onHome) {
    viaRoute();
    return;
  }
  // Home has loaded this module already; a static import would put the drawer
  // into the bar every page loads.
  void import("../features/brief/brief.queue").then(
    ({ openQueue }) => openQueue(undefined, "focus"),
    (error: unknown) => {
      console.warn("The top bar could not load the Worklist drawer", error);
      viaRoute();
    },
  );
}

/** The quiet way to the Worklist from every page; the phone's bar has its own. */
function TopBarWorklist({ route }: Readonly<{ route: Route }>) {
  const t = useT();
  const hidden = useHiddenCoreFeatures();
  if (!screenEnabled("worklist", hidden)) return null;
  return (
    <Button
      variant="ghost"
      className="topbar-worklist"
      onClick={() => openWorklistFocus(route.screen === "home")}
    >
      <ListChecks aria-hidden />
      {t("nav.worklist")}
    </Button>
  );
}

export function TopBar({
  route,
  onOpenSearch,
  held = false,
}: Readonly<{
  route: Route;
  onOpenSearch: (seed?: string) => void;
  /** The onboarding gate holds the reader: a way back to setup stands where
   *  the setup reminder, the outbox and the bell would. */
  held?: boolean;
}>) {
  const t = useT();
  const hash = useHash();
  const [params] = useUrlParams();
  // Every list the bar stands over is noted, so a record opened from it can
  // lead back to it with the same filter.
  useEffect(() => rememberListAddress(hash), [hash]);
  useRecordSteps(route);
  const searchRef = useRef<HTMLButtonElement>(null);
  // The page heading under the bar already names the page, and the account
  // menu carries the setup reminder at this width.
  const phone = usePhoneViewport();
  const sideReadsMayStart = useFirstScreenSettled();
  const back = belowList(route);
  const toWorklist = back && worklistReturnHref(hash) !== undefined;
  return (
    <header className="topbar">
      {(back || phone) && (
        <div className="topbar-lead">
          {/* The installed app has no browser Back, so a record page carries
              its own way out. */}
          {back && (
            <IconAction
              label={t(toWorklist ? "brief.queue.back" : "shell.back")}
              icon={<ArrowLeft />}
              onClick={() => goBack(route, hash)}
            />
          )}
          {phone && <TopBarHome />}
        </div>
      )}
      <TopBarSearch
        onOpenSearch={onOpenSearch}
        buttonRef={searchRef}
        term={searchedTerm(route, params)}
      />
      <div className="topbar-trail">
        {/* Before the account chip, which is the strip's last word: the bell is
            something waiting FOR the reader, and the chip is who the reader is.
            Reading right to left, identity is the anchor and everything that
            wants their attention stacks up before it. */}
        {!phone && !held && <TopBarWorklist route={route} />}
        {/* Keyed on the route: a step's action navigates, and the new page
            should not open under a panel left over from the last one. */}
        {!phone && !held && sideReadsMayStart && (
          <Suspense fallback={null}>
            <SetupReminder
              key={routeHash(route)}
              onHide={() => searchRef.current?.focus()}
            />
          </Suspense>
        )}
        {held ? (
          <AppLink className="btn btn-ghost" href={routeHash(ONBOARDING_ENTRY)}>
            {t("shell.backToSetup")}
          </AppLink>
        ) : (
          <>
            <OutboxButton />
            <NotificationBell />
          </>
        )}
        {/* The phone shows no Settings level, so the menu that leads there
            says the page is one of its own. */}
        <AccountMenu current={phone && underSettings(route)} />
      </div>
    </header>
  );
}
