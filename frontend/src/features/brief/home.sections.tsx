// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ExtensionDescriptor } from "@composition/extensions";
import {
  type ComponentType,
  Fragment,
  type ReactNode,
  Suspense,
  useState,
} from "react";
import { PendingBody } from "../../design-system/atoms";
import { CardBoundary } from "../../design-system/cardboundary";
import { useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { APPROVAL_PARAM } from "../../lib/approvalhref";
import {
  type ExtensionHomeSection,
  homeLayout,
} from "../../lib/extensionhome";
import type { ExtensionHomeRegistry } from "../../lib/extensions";
import { composedHomes } from "../../lib/extensionscreens";
import { useMe } from "../../lib/session";
import { useUrlParams } from "../../lib/urlstate";
import { Quiet } from "./brief.deferred";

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

export const loadApproval = () => import("../automations/approvaldrawer");

const ApprovalDrawer = lazy(
  async () => ({ default: (await loadApproval()).LinkedApprovalDrawer }),
  "complete",
  Quiet,
);

/**
 * A link to one decision, from a notice or a receipt, opens it over Home. Once
 * opened it stays mounted, so closing it plays the drawer's exit. A unit's
 * whole Home keeps it too, so the link opens whichever Home is drawn.
 */
export function LinkedApprovalDrawer() {
  const [params] = useUrlParams();
  const [asked, setAsked] = useState(false);
  if (params.get(APPROVAL_PARAM) && !asked) setAsked(true);
  return asked ? <ApprovalDrawer /> : null;
}
