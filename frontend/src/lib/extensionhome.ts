// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  EXTENSION_HOME_SECTIONS,
  type ExtensionDescriptor,
  type ExtensionHomeSection,
  extensions,
} from "@composition/extensions";
import type { ComponentType } from "react";
import { type AccessSnapshot, grants } from "./accessgrants";
import {
  type ExtensionHomeRegistry,
  isExtensionRbacObject,
} from "./extensions";

// Home as an ordered list of named sections, and what a unit may declare to
// tailor it (extension.Home in Go). The core draws every core section itself
// and fences each unit part by the unit's RBAC object. A change only orders
// and hides what the core draws, so no change shows a reader more than their
// role may read.

export { EXTENSION_HOME_SECTIONS, type ExtensionHomeSection };

/** One place in Home's layout: a core section or a section a unit adds. */
export type HomeSlot =
  | Readonly<{ kind: "core"; section: ExtensionHomeSection }>
  | Readonly<{
      kind: "unit";
      key: string;
      unit: string;
      Component: ComponentType;
    }>;

const isCoreSection = (
  name: string | undefined,
): name is ExtensionHomeSection =>
  EXTENSION_HOME_SECTIONS.some((section) => section === name);

/** The unit's named export for Home, or undefined: a unit may ship none. */
function exportOf(
  components: ExtensionHomeRegistry,
  unit: string,
  name: string | undefined,
): ComponentType | undefined {
  // Object.hasOwn, not a bare index: a unit named `constructor` would
  // otherwise read Object itself off the prototype chain.
  const byUnit = Object.hasOwn(components, unit) ? components[unit] : undefined;
  return byUnit && name && Object.hasOwn(byUnit, name)
    ? byUnit[name]
    : undefined;
}

const mayRead = (snapshot: AccessSnapshot, object: string | undefined) =>
  object !== undefined &&
  isExtensionRbacObject(object) &&
  grants(snapshot, object, "read");

/**
 * Home's sections, in order, for this reader. The core's own order is changed
 * by each unit's moves, in registry order. An added section follows its anchor
 * and the sections other units added there before it, and is left out when the
 * reader lacks read on its object or the unit ships no component. A hidden
 * section stays a place to anchor to and is dropped last.
 */
export function homeLayout(
  snapshot: AccessSnapshot,
  components: ExtensionHomeRegistry,
  registry: readonly ExtensionDescriptor[] = extensions,
): readonly HomeSlot[] {
  const order = EXTENSION_HOME_SECTIONS.map(
    (section): HomeSlot => ({ kind: "core", section }),
  );
  const hidden = new Set<ExtensionHomeSection>();
  const indexOf = (anchor: string | undefined) =>
    order.findIndex((slot) => slot.kind === "core" && slot.section === anchor);
  const placeAfter = (anchor: string | undefined, slot: HomeSlot) => {
    let at = isCoreSection(anchor) ? indexOf(anchor) + 1 : 0;
    while (order[at]?.kind === "unit") at += 1;
    order.splice(at, 0, slot);
  };
  for (const unit of registry) {
    for (const change of unit.home?.changes ?? []) {
      if (change.action === "add") {
        const Component = exportOf(components, unit.name, change.export);
        if (Component && mayRead(snapshot, change.object)) {
          placeAfter(change.after, {
            kind: "unit",
            key: `${unit.name}:${change.export}`,
            unit: unit.name,
            Component,
          });
        }
      } else if (isCoreSection(change.section)) {
        if (change.action === "hide") {
          hidden.add(change.section);
        } else {
          order.splice(indexOf(change.section), 1);
          placeAfter(change.after, { kind: "core", section: change.section });
        }
      }
    }
  }
  return order.filter(
    (slot) => slot.kind === "unit" || !hidden.has(slot.section),
  );
}

/** The one Home a unit offers in the core's place, for a reader who may open it. */
export function homeReplacement(
  snapshot: AccessSnapshot,
  components: ExtensionHomeRegistry,
  registry: readonly ExtensionDescriptor[] = extensions,
): Readonly<{ unit: string; Component: ComponentType }> | null {
  for (const unit of registry) {
    const replace = unit.home?.replace;
    if (!replace) continue;
    const Component = exportOf(components, unit.name, replace.export);
    if (Component && mayRead(snapshot, replace.object)) {
      return { unit: unit.name, Component };
    }
  }
  return null;
}

/** Whether any composed unit offers a replacement, whoever may open it. */
export function declaresHomeReplacement(
  registry: readonly ExtensionDescriptor[] = extensions,
): boolean {
  return registry.some((unit) => unit.home?.replace !== undefined);
}
