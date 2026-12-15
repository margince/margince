// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense, useState } from "react";
import { lazy } from "../i18n/lazy";

/**
 * A component whose code loads the first time `isOpen` says it is asked for.
 *
 * It stays mounted from then on, so closing it plays its exit. Until the first
 * open it draws nothing and fetches nothing. The caller names the dynamic
 * import, so each feature keeps its own edge to the code it opens.
 */
export function lazyWhenAsked<Props extends object>(
  load: () => Promise<{ default: (props: Props) => ReactNode }>,
  isOpen: (props: Props) => boolean,
) {
  const deferred = lazy<Props>(load);
  return (props: Props) => (
    <WhenAsked view={deferred} open={isOpen(props)} props={props} />
  );
}

function WhenAsked<Props extends object>({
  view: View,
  open,
  props,
}: Readonly<{
  view: (props: Props) => ReactNode;
  open: boolean;
  props: Props;
}>) {
  const [asked, setAsked] = useState(false);
  if (open && !asked) setAsked(true);
  return asked ? (
    <Suspense fallback={null}>
      <View {...props} />
    </Suspense>
  ) : null;
}
