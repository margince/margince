// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ExtensionDescriptor } from "@composition/extensions";
import { type ComponentType, Fragment, type ReactNode, Suspense } from "react";
import { PendingBody } from "../../design-system/atoms";
import { CardBoundary } from "../../design-system/cardboundary";
import { useT } from "../../i18n";
import { type ExtensionHomeSection, homeLayout } from "../../lib/extensionhome";
import type { ExtensionHomeRegistry } from "../../lib/extensions";
import { composedHomes } from "../../lib/extensionscreens";
import { useMe } from "../../lib/session";

/**
 * A section a unit adds to Home, drawn as the core draws its own. A render
 * failure stays in this section behind a retry. A unit that loads late shows
 * the core's loading body meanwhile.
 */
export function UnitHomeSection({
  unit,
  Component,
}: Readonly<{ unit: string; Component: ComponentType }>) {
  const t = useT();
  return (
    <section data-home-unit={unit}>
      <CardBoundary>
        <Suspense fallback={<PendingBody label={t("state.loading")} />}>
          <Component />
        </Suspense>
      </CardBoundary>
    </section>
  );
}

/**
 * Home's front page as the installation's units arranged it. The core hands
 * over each of its own sections already built. The layout only orders, hides
 * and adds, so a section the reader may not see still answers for itself.
 */
export function HomeSections({
  parts,
  registry,
  components = composedHomes,
}: Readonly<{
  parts: Readonly<Record<ExtensionHomeSection, ReactNode>>;
  registry?: readonly ExtensionDescriptor[];
  components?: ExtensionHomeRegistry;
}>) {
  const me = useMe();
  return (
    <>
      {homeLayout(me.data, components, registry).map((slot) =>
        slot.kind === "core" ? (
          <Fragment key={slot.section}>{parts[slot.section]}</Fragment>
        ) : (
          <UnitHomeSection
            key={slot.key}
            unit={slot.unit}
            Component={slot.Component}
          />
        ),
      )}
    </>
  );
}

/**
 * A unit's whole Home, drawn in the page gutter. A failure stays behind the
 * card's retry and a late load shows the loading body. The children sit
 * outside both, so nothing the unit does can hold them back.
 */
export function UnitHomeScreen({
  unit,
  Component,
  children,
}: Readonly<{ unit: string; Component: ComponentType; children?: ReactNode }>) {
  const t = useT();
  return (
    <div className="wrap" data-home-unit={unit}>
      {children}
      <CardBoundary>
        <Suspense fallback={<PendingBody label={t("state.loading")} />}>
          <Component />
        </Suspense>
      </CardBoundary>
    </div>
  );
}
