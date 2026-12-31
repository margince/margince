// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The records an activity is filed under, named and reachable.
//
// The link table carries ids and no names, so naming one is a record read.
// Each name is `EntityRef`, so a record the reader may not resolve degrades
// here the same way it does everywhere else in the product.

import { Fragment, type ReactNode } from "react";
import type { components } from "../api/schema";
import { Avatar } from "../design-system/avatar";
import { type AvatarKind, avatarKindOf } from "../design-system/avatarfallback";
import {
  FolderKanban,
  Handshake,
  type LineIcon,
  UserPlus,
} from "../design-system/icons";
import { Chip } from "../design-system/readings";
import { recordEnabled, useHiddenCoreFeatures } from "../lib/corefeatures";
import { ENTITY } from "../lib/entity";
import { valueFor } from "../lib/labelfor";
import { routeHash } from "../lib/router";
import { EntityRef } from "./entityref";
import { useEntityName } from "./entityref.queries";
import "./recordlinks.css";

type ActivityLink = components["schemas"]["ActivityLink"];

/**
 * Most specific first: a task raised for a lead is ABOUT that lead even when it
 * also names the company the lead came from.
 *
 * Mirrors `linkPriority` in backend/internal/compose/attentionseam.go, which
 * picks the record a Worklist row names. Kept in step so the task panel and the
 * Focus card name the same record first.
 */
const MOST_SPECIFIC_FIRST: readonly ActivityLink["entity_type"][] = [
  "lead",
  "deal",
  "project",
  "contact",
  "company",
];

/**
 * The links in the order above. A stable sort, so two links of one kind keep
 * the order the server sent them in.
 */
export function mostSpecificFirst(
  links: readonly ActivityLink[],
): ActivityLink[] {
  const rank = (link: ActivityLink) =>
    MOST_SPECIFIC_FIRST.indexOf(link.entity_type);
  return [...links].sort((a, b) => rank(a) - rank(b));
}

/**
 * The links as a line of record names, parted by commas, or by each one's face
 * where they are `marked`. Null when there are none, as an empty element is truthy.
 */
export function RecordLinks({
  links,
  newTab = false,
  marked = false,
}: Readonly<{
  links: readonly ActivityLink[];
  newTab?: boolean;
  marked?: boolean;
}>) {
  const disabled = useHiddenCoreFeatures();
  const available = links.filter((link) =>
    recordEnabled(link.entity_type, disabled),
  );
  if (available.length === 0) {
    return null;
  }
  if (marked) {
    return available.map((link) => (
      <Fragment key={`${link.entity_type}:${link.entity_id}`}>
        <span className="record-mark">
          <RecordFace link={link} />
          <EntityRef
            kind={link.entity_type}
            id={link.entity_id}
            newTab={newTab}
          />
        </span>{" "}
      </Fragment>
    ));
  }
  return (
    <>
      {available.map((link, index) => (
        <Fragment key={`${link.entity_type}:${link.entity_id}`}>
          {index > 0 && ", "}
          <EntityRef
            kind={link.entity_type}
            id={link.entity_id}
            newTab={newTab}
          />
        </Fragment>
      ))}
    </>
  );
}

// Drawn once the name is known, because the face is made from it.
function RecordFace({ link }: Readonly<{ link: ActivityLink }>) {
  const { entity_type: kind, entity_id: id } = link;
  const { name } = useEntityName(kind, id);
  const Icon = RECORD_CHIP_ICONS[kind];
  if (!name) return null;
  return (
    <span className="record-mark-face" aria-hidden="true">
      {Icon ? (
        <Icon />
      ) : (
        <Avatar name={name} identity={id} kind={avatarKindOf(kind)} />
      )}
    </span>
  );
}

/**
 * The mark a record chip carries for a kind with no face. A contact or a
 * company is drawn as its Avatar instead, so it has no entry here.
 */
export const RECORD_CHIP_ICONS: Partial<
  Record<ActivityLink["entity_type"], LineIcon>
> = {
  deal: Handshake,
  lead: UserPlus,
  project: FolderKanban,
};

/**
 * The links as a row of chips, the way a Home card names who and what a task
 * is with. Each chip opens its record in place.
 */
export function RecordLinkChips({
  links,
}: Readonly<{ links: readonly ActivityLink[] }>) {
  const disabled = useHiddenCoreFeatures();
  return links
    .filter((link) => recordEnabled(link.entity_type, disabled))
    .map((link) => (
      <RecordLinkChip
        key={`${link.entity_type}:${link.entity_id}`}
        link={link}
      />
    ));
}

/**
 * One record as a chip: its face, or the icon of a kind with none, then its
 * name. A long name wraps inside a phone's row.
 */
export function RecordMarkChip({
  id,
  name,
  icon,
  kind,
  href,
  children = name,
}: Readonly<{
  id: string;
  name: string;
  icon?: LineIcon;
  // The face's silhouette when no icon stands for the record; a human if unsaid.
  kind?: AvatarKind;
  href?: string;
  children?: ReactNode;
}>) {
  const mark = icon
    ? { icon }
    : { lead: <Avatar name={name} identity={id} kind={kind} /> };
  return (
    <Chip dense wrap appHref={href} {...mark}>
      {children}
    </Chip>
  );
}

function RecordLinkChip({ link }: Readonly<{ link: ActivityLink }>) {
  const { entity_type: kind, entity_id: id } = link;
  const { name } = useEntityName(kind, id);
  const icon = RECORD_CHIP_ICONS[kind];
  const entity = valueFor(ENTITY, kind, null);
  // Only a resolved name is a link; until then the chip says what the read
  // knows, the way every other reference to a record does.
  return name && entity ? (
    <RecordMarkChip
      id={id}
      name={name}
      icon={icon}
      kind={avatarKindOf(kind)}
      href={routeHash(entity.route(id))}
    />
  ) : (
    <RecordMarkChip
      id={id}
      name={name ?? id}
      icon={icon}
      kind={avatarKindOf(kind)}
    >
      <EntityRef kind={kind} id={id} asText />
    </RecordMarkChip>
  );
}
