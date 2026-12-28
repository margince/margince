// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The ways from a row to the records behind it, as lines of its menu.

import { AppLink } from "../../design-system/applink";
import { useActionGlyph } from "../../design-system/menurows";
import { OffsiteLink } from "../../design-system/offsitelink";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { valueFor } from "../../lib/labelfor";
import { useRecordHref } from "../../lib/recordhref";
import { contactHref, employerOf, subjectHref } from "../../lib/worklistcopy";
import { businessProviderName } from "./worklist.businessreply";
import type { WorklistItem } from "./worklist.queries";

type RecordType = NonNullable<WorklistItem["subject"]>["type"];

const OPEN_RECORD: Readonly<Record<RecordType, MessageKey | undefined>> = {
  // An activity has no page of its own.
  activity: undefined,
  contact: "notifications.action.openContact",
  company: "notifications.action.openCompany",
  deal: "notifications.action.openDeal",
  lead: "notifications.action.openLead",
  project: "notifications.action.openProject",
};

export type RecordWay = Readonly<{ href: string; label: MessageKey }>;

/** Every record the row names, once each: who, their company, what it is about. */
export function useRecordWays(item: WorklistItem): readonly RecordWay[] {
  const listed = useRecordHref();
  const { contact, subject } = item;
  const employer = contact && employerOf(contact);
  const about = subject && subjectHref(item);
  const label = subject && valueFor(OPEN_RECORD, subject.type, undefined);
  const named: RecordWay[] = [
    ...(contact
      ? [
          {
            href: contactHref(contact),
            label: "notifications.action.openContact" as const,
          },
        ]
      : []),
    ...(employer
      ? [
          {
            href: employer.href,
            label: "notifications.action.openCompany" as const,
          },
        ]
      : []),
    ...(about && label ? [{ href: about, label }] : []),
  ].map((way) => ({ ...way, href: listed(way.href) }));
  return named.filter(
    (way, at) => named.findIndex(({ href }) => href === way.href) === at,
  );
}

/** A verb that goes somewhere: on the row a button's face, in the menu a line. */
export function WayLink({ href, label }: RecordWay) {
  const t = useT();
  const glyph = useActionGlyph("open");
  return (
    <AppLink className="btn btn-ghost" href={href}>
      {glyph}
      {t(label)}
    </AppLink>
  );
}

/** The provider's own app, for a chat that came in through a linked account. */
export function NativeChatLine({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const glyph = useActionGlyph("preview");
  const reply = item.business_reply;
  if (!reply?.native_url) return null;
  return (
    <OffsiteLink className="btn btn-ghost" href={reply.native_url}>
      {glyph}
      {t("worklist.businessReply.native", {
        provider: businessProviderName(reply.provider, t),
      })}
    </OffsiteLink>
  );
}
