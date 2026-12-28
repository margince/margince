// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense, useEffect, useState } from "react";
import { CompleteLocale } from "../i18n";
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

type View<Props extends object> = (props: Props) => ReactNode;

/**
 * As `lazyWhenAsked`, but the code loads behind the page that draws it closed,
 * so once it is there the first open is immediate.
 *
 * Closed code that fails to load leaves the page as it is. The open asks for it
 * once more, and what fails then is the page's to report.
 */
export function lazyBehindPage<Props extends object>(
  load: () => Promise<{ default: View<Props> }>,
  isOpen: (props: Props) => boolean,
): View<Props> {
  let loaded: View<Props> | undefined;
  const code: Code<Props> = {
    load: async () => {
      const { default: Loaded } = await load();
      loaded ??= (props) => (
        <CompleteLocale>
          <Loaded {...props} />
        </CompleteLocale>
      );
    },
    view: () => loaded ?? lazy(load),
  };
  return (props) => (
    <BehindPage code={code} open={isOpen(props)} props={props} />
  );
}

type Code<Props extends object> = Readonly<{
  load: () => Promise<void>;
  /** The loaded view, or one that loads as it is drawn. */
  view: () => View<Props>;
}>;

function BehindPage<Props extends object>({
  code,
  open,
  props,
}: Readonly<{ code: Code<Props>; open: boolean; props: Props }>) {
  // Kept once chosen: another component here would restart the open one.
  const [Shown, setShown] = useState<View<Props>>();
  if (open && !Shown) setShown(() => code.view());
  useEffect(() => {
    code.load().catch(() => undefined);
  }, [code]);
  return Shown ? (
    <Suspense fallback={null}>
      <Shown {...props} />
    </Suspense>
  ) : null;
}
