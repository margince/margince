// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { MessageKey } from "../i18n/en";
import { approvalHref } from "../lib/approvalhref";
import { auditHistoryHref } from "../lib/auditloglink";
import { captureReviewTarget } from "../lib/capturereview";
import {
  type EntityKind,
  isEntityKind,
  isExtensionEntityKind,
  recordRoute,
} from "../lib/entity";
import { extensionRecordHref } from "../lib/extensionentries";
import { labelFor } from "../lib/labelfor";
import { ACTION_PARAM, ASSIGN_ACTION } from "../lib/leads.address";
import { noticeFamily } from "../lib/noticekind";
import { routeHash } from "../lib/router";
import { settingsHref } from "../lib/settingsrouting";
import { signatureReviewHref } from "../lib/signaturereviewlink";
import {
  healthSectionForSource,
  settingsHealthHref,
} from "../lib/systemhealthlinks";
import { hashWithParams } from "../lib/urlstate";

type NoticeTarget = NonNullable<
  components["schemas"]["NotificationItem"]["target"]
>;

/** The views the installed units declared for their record kinds, by kind. */
export type RecordKindViews = readonly { name: string; view?: string }[];

/** Where a notice sends its reader, and the verb that names the trip. */
export type NoticeAction = { href: string; label: MessageKey };

// Keyed by every record kind, so a kind the registry gains fails to compile
// here until its notices can name their verb.
const OPEN_RECORD: Readonly<Record<EntityKind, MessageKey>> = {
  contact: "notifications.action.openContact",
  company: "notifications.action.openCompany",
  deal: "notifications.action.openDeal",
  lead: "notifications.action.openLead",
  project: "notifications.action.openProject",
};

/**
 * The one move a notice offers besides settling it, or undefined for a notice
 * that names nothing the app can open.
 */
export function noticeAction(
  target: NoticeTarget | undefined,
  kindViews: RecordKindViews = [],
): NoticeAction | undefined {
  if (!target) return undefined;
  if (target.type === "approval") {
    return {
      href: approvalHref(target.id),
      label: "notifications.action.review",
    };
  }
  if (target.type === "approval_history") {
    return {
      href: auditHistoryHref("approval", target.id),
      label: "notifications.action.review",
    };
  }
  if (target.type === "data_task") {
    return {
      href: settingsHealthHref(healthSectionForSource("updates")),
      label: "notifications.action.systemHealth",
    };
  }
  if (target.type === "knowledge_document") {
    return {
      href: `/v1/knowledge/documents/${encodeURIComponent(target.id)}`,
      label: "corpusAsk.openFile",
    };
  }
  if (target.type === "legal_entity" || target.type === "signature_template") {
    return {
      href: routeHash(
        settingsHref(
          "company",
          target.type === "legal_entity" ? "entities" : "email",
        ),
      ),
      label: "signatureTemplate.title",
    };
  }
  if (target.type === "retained_email_signature") {
    return {
      href: signatureReviewHref(target.id),
      label: "notifications.action.review",
    };
  }
  if (target.type === "email_signature") {
    return {
      href: routeHash(settingsHref("account")),
      label: "settings.signatureEdit",
    };
  }
  if (isExtensionEntityKind(target.type)) {
    const view = kindViews.find((kind) => kind.name === target.type)?.view;
    return {
      href: extensionRecordHref(target.type, target.id, view),
      label: "notifications.action.openExtensionRecord",
    };
  }
  const route = recordRoute(target.type, target.id);
  if (!route || !isEntityKind(target.type)) return undefined;
  return { href: routeHash(route), label: labelFor(OPEN_RECORD, target.type) };
}

// A new website lead, and the reminder that one still waits for a reply.
const HANDED_ON: readonly ReturnType<typeof noticeFamily>[] = [
  "websiteLead",
  "leadDeadline",
];

/**
 * The second choice on a waiting lead: hand it to a colleague, on the record's
 * page. The server says whether the reader still may. Having read the line does
 * not, because nobody has the lead yet.
 */
export function noticeAssignHref(
  notice: Readonly<{
    kind: string;
    target?: NoticeTarget;
    assignable?: boolean;
  }>,
): string | undefined {
  const { target } = notice;
  if (
    !HANDED_ON.includes(noticeFamily(notice.kind)) ||
    notice.assignable !== true ||
    (target?.type !== "lead" && target?.type !== "contact")
  ) {
    return undefined;
  }
  const route = recordRoute(target.type, target.id);
  return (
    route &&
    hashWithParams(routeHash(route), new Map([[ACTION_PARAM, ASSIGN_ACTION]]))
  );
}

// Booking changes open the meeting. Team link requests open meeting settings, and
// a stopped overnight preparation opens its switch.
export function noticeKindAction(
  kind: string,
  target?: NoticeTarget,
): NoticeAction | undefined {
  if (target?.type === "activity" && noticeFamily(kind) === "booking")
    return {
      href: routeHash({ screen: "book", id: `meeting-${target.id}` }),
      label: "standing.exchange.view.meeting",
    };
  if (kind === "capture_threads_unchecked") {
    const target = captureReviewTarget("held");
    return {
      href: hashWithParams(routeHash(target.route), target.params),
      label: "heldThreads.title",
    };
  }
  if (kind === "overnight_stopped")
    return {
      href: routeHash(settingsHref("account")),
      label: "notifications.action.overnight",
    };
  if (kind !== "meeting_team_request") return undefined;
  return {
    href: routeHash(settingsHref("meetings")),
    label: "scheduling.settings",
  };
}
