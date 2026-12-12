// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The meeting-brief drawer for a row that may never open it. Its code loads the
// first time it opens, and it stays mounted after, so closing plays its exit.

import { type ComponentProps, Suspense, useState } from "react";
import { lazy } from "../../i18n/lazy";
import type { MeetingBriefDrawer } from "./drawer";

const Drawer = lazy(async () => ({
  default: (await import("./drawer")).MeetingBriefDrawer,
}));

export function LazyMeetingBriefDrawer(
  props: ComponentProps<typeof MeetingBriefDrawer>,
) {
  const [asked, setAsked] = useState(false);
  if (props.open && !asked) setAsked(true);
  return asked ? (
    <Suspense fallback={null}>
      <Drawer {...props} />
    </Suspense>
  ) : null;
}
