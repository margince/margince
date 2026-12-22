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
 * A section a unit adds to Home, drawn as the core draws its own: a render
 * failure stays in this section behind a retry, and a unit that loads its code
 * or data late shows the core's loading body meanwhile.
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
 * over each of its own sections already built, and the layout only orders,
 * hides and adds: a section the reader may not see still answers for itself.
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
