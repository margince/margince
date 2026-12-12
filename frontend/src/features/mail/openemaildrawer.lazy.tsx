// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The email drawer for a screen that may never open it, such as Home. Its code
// and the composer behind it load the first time a mail is opened. From then on
// it stays mounted, so closing it plays the drawer's exit.

import { type ComponentProps, Suspense, useState } from "react";
import { lazy } from "../../i18n/lazy";
import type { OpenEmailDrawer } from "./openemaildrawer";

const Drawer = lazy(async () => ({
  default: (await import("./openemaildrawer")).OpenEmailDrawer,
}));

export function LazyOpenEmailDrawer(
  props: ComponentProps<typeof OpenEmailDrawer>,
) {
  const [asked, setAsked] = useState(false);
  if (props.activityId && !asked) setAsked(true);
  return asked ? (
    <Suspense fallback={null}>
      <Drawer {...props} />
    </Suspense>
  ) : null;
}
