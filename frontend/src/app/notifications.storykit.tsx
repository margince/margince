// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { userEvent, within } from "storybook/test";
import type { components } from "../api/schema";
import { en as englishCopy } from "../i18n/en";
import { OpenSourceProvider } from "../lib/opensource";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../testing/story-utils";
import { NotificationBell } from "./notificationbell";

// The bell and its centre read one endpoint, so a story is one answer of it.
// The stage is a strip-like row, because the panel hangs beneath the bar.

export type Notice = components["schemas"]["NotificationItem"];

const HOUR_MS = 3_600_000;

// Relative to the reader's clock, so a story keeps its Today and Yesterday.
export function hoursAgo(hours: number): string {
  return new Date(Date.now() - hours * HOUR_MS).toISOString();
}

export function notice(
  id: string,
  subject: string,
  extra: Partial<Notice> = {},
): Notice {
  return {
    id,
    kind: "lead_sla",
    subject,
    created_at: hoursAgo(1),
    counted: extra.read_at === undefined,
    ...extra,
  };
}

// More unread than the bell's disc can print, so it shows "99+".
export const overflowingNotices: readonly Notice[] = Array.from(
  { length: 134 },
  (_, index) =>
    notice(`n${index}`, `Lead ${index + 1} is past its deadline`, {
      created_at: hoursAgo(index),
    }),
);

// A stage move as the automation stores it: the server's English sentence and
// the stage it left, with the reader's own wording beside them.
export function stageMoveNotice(
  id: string,
  move: Readonly<{ deal: string; from: string; to: string; by: string }>,
  extra: Partial<Notice> = {},
): Notice {
  const subject = `${move.deal} moved to ${move.to}`;
  const body = `Previous stage: ${move.from}`;
  return notice(id, subject, {
    kind: "automation",
    body,
    system_display: { locale: "en", subject, body },
    origin: {
      event_id: `${id}-event`,
      actor_type: "human",
      actor_id: "human:1",
      actor_name: move.by,
      occurred_at: extra.created_at ?? hoursAgo(1),
      stage_change: { from_name: move.from, to_name: move.to },
    },
    ...extra,
  });
}

export const AGENT_ORIGIN: Notice["origin"] = {
  event_id: "44444444-4444-4444-8444-444444444444",
  actor_type: "agent",
  actor_id: "agent:drafter",
  occurred_at: hoursAgo(1),
};

// The answer a refused read or write gets from the server.
export function refusal(): Response {
  return jsonResponse(
    {
      type: "about:blank",
      title: "Internal Server Error",
      status: 500,
      code: "internal",
      detail: "the notice store is unavailable",
    },
    500,
  );
}

export function noticesRoute(notices: readonly Notice[]): RouteMap {
  return {
    "GET /notices": () =>
      jsonResponse({
        items: notices,
        unread_count: notices.filter((row) => row.counted).length,
      }),
  };
}

// Two presses, so a test can tell one press's undo from the other's.
const PRESSES = ["press-1", "press-2"] as const;

// The centre as the server keeps it: a bulk settle reads what is unread, and
// its undo puts back only that. `arriving` lands after the first press.
export function settlingRoutes(
  notices: readonly Notice[],
  arriving: readonly Notice[] = [],
): RouteMap {
  let rows = notices;
  const settledBy = new Map<string, ReadonlyMap<string, Notice>>();
  const undoRoute = (press: string) => () => {
    const settled = settledBy.get(press);
    rows = rows.map((row) => settled?.get(row.id) ?? row);
    settledBy.set(press, new Map());
    return new Response(null, { status: 204 });
  };
  return {
    "GET /notices": () =>
      jsonResponse({
        items: rows,
        unread_count: rows.filter((row) => row.counted).length,
      }),
    "POST /notices/read-all": () => {
      const press = PRESSES[settledBy.size];
      const unread = rows.filter((row) => row.read_at === undefined);
      if (press === undefined || unread.length === 0) {
        return new Response(null, { status: 204 });
      }
      const first = settledBy.size === 0;
      settledBy.set(press, new Map(unread.map((row) => [row.id, row])));
      rows = rows.map((row) =>
        row.read_at === undefined
          ? { ...row, read_at: hoursAgo(0), counted: false }
          : row,
      );
      rows = first ? [...arriving, ...rows] : rows;
      return jsonResponse({
        id: press,
        marked_read_count: unread.filter((row) => row.counted).length,
      });
    },
    ...Object.fromEntries(
      PRESSES.map((press) => [
        `POST /notices/read-all/${press}/undo`,
        undoRoute(press),
      ]),
    ),
  };
}

export function bellStage(
  routes: RouteMap,
  around: (bell: ReactNode) => ReactNode = (bell) => bell,
) {
  return () => {
    installFetchStub({ "GET /me": meRoute({}), ...routes });
    return (
      <StoryProviders>
        <div className="topbar">
          <div className="topbar-lead" />
          <div />
          <div className="topbar-trail">
            <OpenSourceProvider openSource={() => undefined}>
              {around(<NotificationBell />)}
            </OpenSourceProvider>
          </div>
        </div>
      </StoryProviders>
    );
  };
}

export async function openCentre({
  canvasElement,
}: Readonly<{ canvasElement: HTMLElement }>): Promise<void> {
  // state: the centre opens only by a press on the bell
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: /^Notifications/,
    }),
  );
  await centreHeading();
}

// Presses Mark all read in the open centre, and answers once its toast is up.
export async function markAllRead(): Promise<void> {
  const page = within(document.body);
  await userEvent.click(
    await page.findByRole("button", {
      name: englishCopy["notifications.markAllRead"],
    }),
  );
  await page.findByRole("button", { name: englishCopy["common.undo"] });
}

export function centreHeading(): Promise<HTMLElement> {
  return within(document.body).findByRole("heading", {
    level: 2,
    name: englishCopy["notifications.centre"],
  });
}
