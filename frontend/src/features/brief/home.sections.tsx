// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ExtensionDescriptor } from "@composition/extensions";
import {
  type ComponentType,
  createContext,
  Fragment,
  type ReactNode,
  Suspense,
  useContext,
} from "react";
import { PendingBody } from "../../design-system/atoms";
import { CardBoundary } from "../../design-system/cardboundary";
import { useT } from "../../i18n";
import {
  type ExtensionHomeSection,
  type HomeSlot,
  homeLayout,
} from "../../lib/extensionhome";
import type { ExtensionHomeRegistry } from "../../lib/extensions";
import { composedHomes } from "../../lib/extensionscreens";
import { useMe } from "../../lib/session";

const Layout = createContext<readonly HomeSlot[] | null>(null);

export function useHomeSectionVisible(section: ExtensionHomeSection) {
  const slots = useContext(Layout);
  return (
    slots === null ||
    slots.some((slot) => slot.kind === "core" && slot.section === section)
  );
}

/** Whether this section stands right after that one, with nothing a unit put between. */
export function useHomeSectionFollows(
  section: ExtensionHomeSection,
  before: ExtensionHomeSection,
) {
  const slots = useContext(Layout);
  if (slots === null) return true;
  const at = slots.findIndex(
    (slot) => slot.kind === "core" && slot.section === section,
  );
  const previous = slots[at - 1];
  return previous?.kind === "core" && previous.section === before;
}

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
  const slots = homeLayout(me.data, components, registry);
  return (
    <Layout.Provider value={slots}>
      {slots.map((slot) =>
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
    </Layout.Provider>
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
