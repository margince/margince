// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type ComponentProps,
  type ReactNode,
  Suspense,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { Modal } from "../../design-system/atoms";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import type { DrawerSpan } from "../../design-system/modal";
import { VoicePaper } from "../../design-system/voice";
import { CompleteLocale, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { markJourney } from "../../lib/journeymarks";
import { closeOnto } from "../../lib/navigatefrom";
import { navigate, useHash } from "../../lib/router";
import { useScrollMemory } from "../../lib/scrollmemory";
import { readStored, STORAGE_KEYS, writeStored } from "../../lib/storage";
import {
  currentParams,
  NO_URL_PARAMS,
  useAddressWriters,
  useUrlParams,
} from "../../lib/urlstate";
import { WorklistReturnScope } from "../../lib/worklist.return";
import {
  drawerOpen,
  QUEUE_ITEM_PARAM,
  WORKLIST_VIEW_PARAM,
} from "../../lib/worklistrouting";
import { drawerScope } from "../worklist/worklist.address";
import { worklistFilterFrom } from "../worklist/worklist.header";
import { Pending } from "./brief.deferred";
import { useLeaveCall } from "./home.pinned";
import "./brief.css";

/** The Worklist screen the drawer holds for team and owner views. */

const loadWorklistScreen = () => import("../worklist/worklist");

/** The reader's own day, drawn from Home's read; loaded when Home mounts. */
type DayDrawer = typeof import("./home.drawer");
let warmedDrawer: DayDrawer | undefined;

export async function loadHomeDrawer() {
  const drawer = await import("./home.drawer");
  warmedDrawer = drawer;
  return drawer;
}

const WorklistScreen = lazy<
  NonNullable<
    ComponentProps<typeof import("../worklist/worklist").WorklistScreen>
  >
>(
  async () => ({ default: (await loadWorklistScreen()).WorklistScreen }),
  "complete",
  Pending,
);

type DayProps = ComponentProps<DayDrawer["HomeDrawer"]>;
const DeferredDay = lazy<DayProps>(async () => ({
  default: (await loadHomeDrawer()).HomeDrawer,
}));

// Preserve the same component through an opening, even if the import finishes mid-render.
function DayQueue(props: DayProps) {
  const [ready] = useState(() => warmedDrawer);
  const loading = (
    <DrawerHead className="home-drawer-head">{props.children}</DrawerHead>
  );
  return (
    <Suspense fallback={loading}>
      {ready ? (
        <CompleteLocale>
          <ready.HomeDrawer {...props} />
        </CompleteLocale>
      ) : (
        <DeferredDay {...props} />
      )}
    </Suspense>
  );
}

// The dials that narrow the drawer. Opening from Home clears them, so it always
// shows the reader's own Today with every category; closing drops them too.
const DRAWER_DIALS = [
  "queue_scope",
  QUEUE_ITEM_PARAM,
  WORKLIST_VIEW_PARAM,
  "filter",
  "owner",
  "selected",
];

export function withoutQueue() {
  const next = new Map(currentParams());
  next.delete("queue");
  for (const dial of DRAWER_DIALS) next.delete(dial);
  return next;
}

/** Close the drawer onto Home as it stood under it. */
export function closeQueue(): void {
  if (drawerOpen(currentParams()))
    closeOnto({ screen: "home" }, withoutQueue());
}

/**
 * Open the drawer on a new entry, so Back closes it. It reads the address as
 * it is now: a second press before the first has drawn adds no second entry.
 * With the drawer already open, an item still selects it.
 */
export function openQueue(item?: string, view?: QueueView): void {
  const next = new Map(currentParams());
  if (drawerOpen(next)) {
    // An open drawer stays as it is, and shows the item a link names.
    if (item && next.get(QUEUE_ITEM_PARAM) !== item) {
      next.set(QUEUE_ITEM_PARAM, item);
      navigate({ screen: "home" }, next);
    }
    return;
  }
  // The Home benchmark times the drawer's first frame from this press.
  markJourney("home:drawer-press");
  for (const dial of DRAWER_DIALS) next.delete(dial);
  next.set("queue", "1");
  if (item) next.set(QUEUE_ITEM_PARAM, item);
  // The Daily edition opens on the tab that lists the item: its round, or the
  // list of its kind. Today is the drawer's own default.
  if (view && view !== "today") next.set(WORKLIST_VIEW_PARAM, view);
  navigate({ screen: "home" }, next);
}

/** Older shared links open the same queue, including its owner and narrowing. */
export function WorklistRedirect({ opensOn }: Readonly<{ opensOn?: string }>) {
  const [params] = useUrlParams();
  const { navigateReplacing } = useAddressWriters();
  useEffect(() => {
    const next = new Map(params);
    next.set("queue", "1");
    next.delete("scope");
    if (params.get("scope"))
      next.set("queue_scope", params.get("scope") ?? "mine");
    else if (opensOn === "unassigned") next.set("queue_scope", "unassigned");
    if (opensOn && opensOn !== "unassigned") next.set("owner", opensOn);
    navigateReplacing({ screen: "home" }, next);
  }, [opensOn, params, navigateReplacing]);
  return null;
}

/** Home's list is the Worklist at default dials, so records opened from it keep the way back. */
export function HomeListReturnScope({
  children,
}: Readonly<{ children: ReactNode }>) {
  return (
    <WorklistReturnScope dials={NO_URL_PARAMS}>{children}</WorklistReturnScope>
  );
}

export type QueueView = Exclude<
  import("./home.drawerread").ListView,
  "waiting"
>;

function isOwnDay(params: ReadonlyMap<string, string>) {
  if (params.get("owner") || params.get("queue_scope")) return false;
  const filter = params.get("filter");
  return (
    !filter ||
    filter === "all" ||
    filter === "decisions" ||
    filter === "system" ||
    params.get(WORKLIST_VIEW_PARAM) === "system"
  );
}

export function BriefQueue() {
  const t = useT();
  const titleId = useId();
  const body = useRef<HTMLDivElement>(null);
  const [params] = useUrlParams();
  // Kept per narrowing for the whole load rather than per history entry: a
  // record's "Back to Worklist" reopens the drawer on a NEW entry, and the
  // reader expects the place they left in this same list.
  const owner = params.get("owner");
  useScrollMemory(body, useHash(), {
    lane: `worklist-drawer:${drawerScope(params)}:${worklistFilterFrom(params)}:${owner ?? ""}`,
    span: "load",
  });
  // Kept by this browser, so every way into the drawer opens it as wide as the
  // reader left it. A shared link carries no one's layout.
  const [span, setSpan] = useState<DrawerSpan>(() =>
    readStored(STORAGE_KEYS.worklistDrawerWide) === "1" ? "window" : "intent",
  );
  const changeSpan = (next: DrawerSpan) => {
    setSpan(next);
    writeStored(STORAGE_KEYS.worklistDrawerWide, next === "window" ? "1" : "0");
  };
  const leaveCall = useLeaveCall();
  return (
    <Modal
      open={drawerOpen(params)}
      onClose={() => {
        leaveCall();
        closeQueue();
      }}
      labelledBy={titleId}
      // The tab that is open, not the first one in the strip.
      initialFocusTo={() =>
        document
          .getElementById(titleId)
          ?.parentElement?.querySelector<HTMLElement>(
            '[aria-pressed="true"]',
          ) ?? null
      }
      intent="drawer-reading"
      span={span}
      onSpanChange={changeSpan}
    >
      {/* A dialog leaves Home's paper, and this one is still Home. */}
      <VoicePaper>
        {isOwnDay(params) ? (
          <DayQueue body={body}>
            <Heading size="large" id={titleId} className="t-h2 modal-title">
              {t("brief.queue.title")}
            </Heading>
          </DayQueue>
        ) : (
          <>
            <DrawerHead>
              <Heading size="large" id={titleId} className="t-h2 modal-title">
                {t("brief.queue.title")}
              </Heading>
              <p className="t-caption">{t("brief.queue.lead")}</p>
            </DrawerHead>
            <DrawerBody className="brief-queue-body" ref={body}>
              <WorklistReturnScope>
                <WorklistScreen embedded />
              </WorklistReturnScope>
            </DrawerBody>
          </>
        )}
      </VoicePaper>
    </Modal>
  );
}
