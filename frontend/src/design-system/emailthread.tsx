// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { ChevronDown, ChevronUp, CircleCheck } from "lucide-react";
import { type ReactNode, useId, useState } from "react";

import type { components } from "../api/schema";
import type { ActivityWhenFormatter } from "../format/activitywhen";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { deliveryUnconfirmed } from "../lib/deliveryreason";
import { labelFor } from "../lib/labelfor";
import { Button } from "./atoms";
import { Avatar } from "./avatar";
import { Callout } from "./callout";
import { EmailEntry, troubleReason } from "./emailentry";
import {
  EmailAttachments,
  EmailEnvelope,
  emailDetailKey,
  partyName,
  readEmailPresentation,
  relaySendOf,
  senderParties,
} from "./emailmessage";
import { EmailReading } from "./emailtext";
import { SurfaceState } from "./surfacestate";
import { ProvenanceTag } from "./trust";
import "./emailthread.css";

type EmailPresentation = components["schemas"]["EmailPresentation"];
type EmailSummary = components["schemas"]["EmailSummary"];

type Renders = Readonly<{
  formatWhen: ActivityWhenFormatter;
  /** Who is reading, so a relay send says "for you" only to its member. */
  viewerUserId?: string;
  /** Names the records a message is filed against, on its envelope. */
  renderRecords?: (presentation: EmailPresentation) => ReactNode;
  renderActions?: (presentation: EmailPresentation) => ReactNode;
}>;

/**
 * A conversation read newest first, inside the email drawer.
 *
 * The newest and originally opened messages stay open; the rest are folded to
 * one `EmailEntry` row each. Opening a row reads that message on its own, so
 * the server decides again whether this reader may see it. `notice` appears
 * above the thread so a sent reply is confirmed beside the newest message.
 */
export function EmailThread({
  presentation,
  formatWhen,
  viewerUserId,
  renderRecords,
  renderActions,
  related,
  notice,
}: Renders &
  Readonly<{
    presentation: EmailPresentation;
    /** What the opened message is the source of, drawn under it. */
    related?: () => ReactNode;
    notice?: string;
  }>) {
  const messages = threadOrder(presentation);
  const newestId = messages[0]?.activity_id ?? presentation.id;
  const [seenNewest, setSeenNewest] = useState(newestId);
  const [opened, setOpened] = useState<ReadonlySet<string>>(
    () => new Set([newestId, presentation.id]),
  );
  if (seenNewest !== newestId) {
    setSeenNewest(newestId);
    setOpened((was) => new Set([...was, newestId]));
  }
  const toggle = (id: string) =>
    setOpened((was) => {
      const next = new Set(was);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  return (
    <div className="emailthread">
      {notice && (
        <p role="status" className="emailthread__notice">
          <CircleCheck aria-hidden="true" />
          {notice}
        </p>
      )}
      <ol className="emailthread__list">
        {messages.map((summary) => {
          const isOpen = opened.has(summary.activity_id);
          const self = summary.activity_id === presentation.id;
          return (
            <li key={summary.activity_id}>
              {!isOpen && (
                <EmailEntry
                  summary={summary}
                  timestamp={formatWhen(
                    summary.occurred_at,
                    summary.occurred_precision,
                  )}
                  onSelect={() => toggle(summary.activity_id)}
                  selected={false}
                />
              )}
              {isOpen && self && (
                <OpenMessage
                  presentation={presentation}
                  formatWhen={formatWhen}
                  viewerUserId={viewerUserId}
                  renderRecords={renderRecords}
                  renderActions={renderActions}
                  related={related}
                  onFold={() => toggle(summary.activity_id)}
                />
              )}
              {isOpen && !self && (
                <ReadMessage
                  activityId={summary.activity_id}
                  formatWhen={formatWhen}
                  viewerUserId={viewerUserId}
                  renderRecords={renderRecords}
                  renderActions={renderActions}
                  onFold={() => toggle(summary.activity_id)}
                />
              )}
            </li>
          );
        })}
      </ol>
    </div>
  );
}

/**
 * The opened message and the page of the thread the read carried, newest
 * first. The opened one is in the list once, whatever the page holds.
 */
export function threadOrder(
  presentation: EmailPresentation,
): readonly EmailSummary[] {
  const others = (presentation.thread?.members ?? []).filter(
    (member) => member.activity_id !== presentation.id,
  );
  return [...others, presentation.summary].sort((a, b) => {
    const byTime = Date.parse(b.occurred_at) - Date.parse(a.occurred_at);
    if (byTime !== 0) return byTime;
    if (a.activity_id === b.activity_id) return 0;
    return a.activity_id < b.activity_id ? 1 : -1;
  });
}

// Another message of the thread, read when the reader opens it.
function ReadMessage({
  activityId,
  formatWhen,
  viewerUserId,
  renderRecords,
  renderActions,
  onFold,
}: Renders & Readonly<{ activityId: string; onFold: () => void }>) {
  const t = useT();
  // Its own segment, so it never draws what another surface was allowed to
  // read. The prefix lets the audience writes refresh it.
  const reader = useId();
  const read = useQuery({
    queryKey: [...emailDetailKey(activityId), reader],
    queryFn: () => readEmailPresentation(activityId),
    staleTime: 0,
    gcTime: 0,
  });
  if (read.data && !read.isError) {
    return (
      <OpenMessage
        presentation={read.data}
        formatWhen={formatWhen}
        viewerUserId={viewerUserId}
        renderRecords={renderRecords}
        renderActions={renderActions}
        onFold={onFold}
      />
    );
  }
  return (
    <SurfaceState
      state={read.isError ? "failed" : "loading"}
      emptyLabel={t("email.detail.none")}
      loadingLabel={t("email.detail.loading")}
      detail={{ onRetry: () => void read.refetch() }}
    >
      {null}
    </SurfaceState>
  );
}

/**
 * One message read whole: who wrote it and when, a line that opens its
 * envelope, its words and its files. A withheld message says so and shows
 * nothing else of itself.
 */
function OpenMessage({
  presentation,
  formatWhen,
  viewerUserId,
  renderRecords,
  renderActions,
  related,
  onFold,
}: Renders &
  Readonly<{
    presentation: EmailPresentation;
    related?: () => ReactNode;
    onFold: () => void;
  }>) {
  const t = useT();
  const [envelope, setEnvelope] = useState(false);
  if (presentation.access.content_state === "withheld") {
    return (
      <div className="emailthread__message">
        <Button variant="ghost" onClick={onFold} aria-expanded="true">
          <ChevronUp aria-hidden="true" />
          {t("common.collapse")}
        </Button>
        <SurfaceState
          loadingLabel={t("email.detail.loading")}
          state="withheld"
          emptyLabel={t("email.detail.none")}
          detail={{ withheldReason: t("email.detail.withheldReason") }}
        >
          {null}
        </SurfaceState>
      </div>
    );
  }
  const relay = relaySendOf(presentation, viewerUserId);
  const sender = senderParties(presentation)[0];
  const name = sender
    ? partyName(sender)
    : t(relay ? "trust.relaySent" : "email.detail.none");
  const toNames = presentation.to.map(partyName).filter(Boolean).join(", ");
  return (
    <article className="emailthread__message" aria-label={name}>
      <div className="emailthread__head">
        <button
          type="button"
          className="emailthread__fold"
          aria-expanded="true"
          onClick={onFold}
        >
          <Avatar name={name} identity={sender?.address ?? name} size="sm" />
          <span className="emailthread__who">
            <span className="emailthread__name">{name}</span>
            {sender && sender.address !== name && (
              <span className="t-caption">{sender.address}</span>
            )}
          </span>
          <span className="t-caption">
            {formatWhen(
              presentation.occurred_at,
              presentation.occurred_precision,
            )}
          </span>
        </button>
        <button
          type="button"
          className="emailthread__envelope t-caption"
          aria-expanded={envelope}
          onClick={() => setEnvelope((was) => !was)}
        >
          {toNames
            ? t("email.thread.toLine", { names: toNames })
            : t("email.thread.details")}
          {envelope ? (
            <ChevronUp aria-hidden="true" />
          ) : (
            <ChevronDown aria-hidden="true" />
          )}
        </button>
      </div>
      {relay && <ProvenanceTag provenance={relay} />}
      <NotDelivered delivery={presentation.summary.delivery} />
      {envelope && (
        <EmailEnvelope presentation={presentation} formatWhen={formatWhen}>
          <FiledUnder presentation={presentation} render={renderRecords} />
        </EmailEnvelope>
      )}
      <TextNotice completeness={presentation.body_completeness} />
      <EmailReading
        activityId={presentation.id}
        language={presentation.language}
        body={presentation.body}
        subject={presentation.summary.subject}
        textUnreadable={presentation.body_completeness === "unreadable"}
      />
      <EmailAttachments files={presentation.attachments} />
      {related?.()}
      {renderActions && (
        <div className="emailthread__actions">
          {renderActions(presentation)}
        </div>
      )}
    </article>
  );
}

// A message that did not arrive says so above its words, with the reason as
// the timeline row words it. Its reader would otherwise take it for one that went.
function NotDelivered({
  delivery,
}: Readonly<{ delivery: EmailPresentation["summary"]["delivery"] }>) {
  const t = useT();
  if (delivery?.reason_code === "sent_by_hand") return null;
  if (delivery?.state !== "parked" && delivery?.state !== "bounced") {
    return null;
  }
  return (
    <Callout tone="danger" kind="standing" title={t(troubleTitle(delivery))}>
      {troubleReason(delivery, t)}
    </Callout>
  );
}

// One bounce of several leaves the others delivered, and an unconfirmed send
// may have arrived, so neither title claims the message failed.
function troubleTitle(
  delivery: NonNullable<EmailPresentation["summary"]["delivery"]>,
): MessageKey {
  if (delivery.state === "bounced") return "email.sentBack";
  return deliveryUnconfirmed(delivery.reason_code)
    ? "email.deliveryUnconfirmed"
    : "email.notDelivered";
}

const TEXT_NOTICES = {
  partial: "email.thread.textPartial",
  unreadable: "email.thread.textUnreadable",
  forwarded: "email.thread.textForwarded",
  unassessed: "email.thread.textUnassessed",
  unverifiable: "email.thread.textUnverifiable",
} as const;

const TEXT_HINTS = {
  partial: "email.thread.textUnreadableHint",
  unreadable: "email.thread.textUnreadableHint",
  unassessed: "email.thread.textUnassessedHint",
  unverifiable: "email.thread.textUnverifiableHint",
} as const;

function TextNotice({
  completeness,
}: Readonly<{ completeness?: EmailPresentation["body_completeness"] }>) {
  const t = useT();
  if (completeness === "forwarded") {
    return <Callout kind="standing" title={t(TEXT_NOTICES.forwarded)} />;
  }
  if (
    completeness !== "partial" &&
    completeness !== "unreadable" &&
    completeness !== "unassessed" &&
    completeness !== "unverifiable"
  ) {
    return null;
  }
  return (
    <Callout kind="standing" title={t(labelFor(TEXT_NOTICES, completeness))}>
      {t(labelFor(TEXT_HINTS, completeness))}
    </Callout>
  );
}

/**
 * The records a message is filed against, on its envelope. The label shows
 * only when the presentation has links. A render prop's element is always
 * truthy, so it cannot tell.
 */
function FiledUnder({
  presentation,
  render,
}: Readonly<{
  presentation: EmailPresentation;
  render?: (presentation: EmailPresentation) => ReactNode;
}>) {
  const t = useT();
  if (!render || presentation.links.length === 0) {
    return null;
  }
  return (
    <p className="emaildetail__party">
      <span className="emaildetail__partyLabel">
        {t("email.detail.filedUnder")}
      </span>
      {render(presentation)}
    </p>
  );
}
