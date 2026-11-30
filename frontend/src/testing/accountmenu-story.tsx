// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useRef } from "react";
import { userEvent, within } from "storybook/test";
import type { components } from "../api/schema";
import { AccountMenu } from "../app/account";
import { TopBarSearch } from "../app/topbar";
import { meFixture } from "./mefixture";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "./story-utils";

// The account menu's story frame. Each story beside account.tsx and its split
// modules renders the menu where the product does.

type SessionUser = components["schemas"]["MeResponse"]["user"];

/** `GET /me` is routed explicitly: an unrouted probe reads as a malformed
 *  session and the block draws its unresolved branch. */
export function stubSession(
  user: Partial<SessionUser> = {},
  routes: RouteMap = {},
) {
  const me = meFixture();
  installFetchStub({
    "GET /me": () => jsonResponse({ ...me, user: { ...me.user, ...user } }),
    ...routes,
  });
}

/** The block in the real `.app` frame and top bar: the frame sets the bar's
 *  layout, so a bare bar draws the wrong height, gutter and drop offset. */
export function TopBarTrail({ children }: Readonly<{ children: ReactNode }>) {
  const searchRef = useRef<HTMLButtonElement>(null);
  return (
    <div className="app railexpanded">
      <div className="rail expanded" />
      <main className="main">
        <header className="topbar">
          <div className="topbar-lead" />
          <TopBarSearch onOpenSearch={() => undefined} buttonRef={searchRef} />
          <div className="topbar-trail">{children}</div>
        </header>
        <div className="scroll" />
      </main>
    </div>
  );
}

/** Open the menu, the way the reader does. The panel's state is component-local
 *  (there is no `startOpen` prop), so the open frames drive the real trigger. */
export async function openMenu({
  canvasElement,
}: {
  canvasElement: HTMLElement;
}) {
  const canvas = within(canvasElement);
  await userEvent.click(canvas.getByRole("button", { name: /account$/i }));
  await canvas.findByRole("menu", { name: "Account" });
}

export async function openThemeFlyout(context: { canvasElement: HTMLElement }) {
  // state: the flyout opens only by a press on its row inside the open menu
  await openMenu(context);
  const canvas = within(context.canvasElement);
  await userEvent.click(canvas.getByRole("menuitem", { name: "Theme" }));
  await within(document.body).findByRole("group", { name: "Theme" });
}

/** Open the menu and then Help and feedback. */
export async function openHelpFlyout(context: { canvasElement: HTMLElement }) {
  await openMenu(context);
  const canvas = within(context.canvasElement);
  await userEvent.click(
    canvas.getByRole("menuitem", { name: "Help and feedback" }),
  );
}

/** The account block in the top bar's trail, over the session `stubSession` set. */
export function AccountMenuFrame() {
  return (
    <StoryProviders>
      <TopBarTrail>
        <AccountMenu />
      </TopBarTrail>
    </StoryProviders>
  );
}
