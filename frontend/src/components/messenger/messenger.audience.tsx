// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Badge, Button, Modal } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessengerContext, MessengerScope } from "./messenger.queries";
import { MessengerTeamComparison } from "./messenger.teamcomparison";

export function MessengerAudience({
  context,
  scope,
  changed,
  onReview,
}: Readonly<{
  context: MessengerContext;
  scope: MessengerScope;
  changed: boolean;
  onReview: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const title = useId();
  const [open, Open] = useState(false);
  const [shown, Shown] = useState(100);
  const room = context.conversation;
  const count = plural("messenger.audienceCount", room.members.length, {
    count: formatNumber(room.members.length, locale),
  });
  return (
    <>
      <div className="messenger-audience-head">
        <Button
          className="messenger-member-count"
          variant="ghost"
          aria-label={`${t(changed ? "messenger.reviewAudience" : "messenger.viewAudience")}, ${count}`}
          onClick={() => Open(true)}
        >
          {count}
        </Button>
        {room.source_url && /^https:\/\//.test(room.source_url) && (
          <AppLink className="messenger-provider-link" href={room.source_url}>
            {t("messenger.openSource")}
          </AppLink>
        )}
      </div>
      <Modal
        intent="drawer-reading"
        open={open}
        onClose={() => Open(false)}
        labelledBy={title}
      >
        <Heading className="modal-title" id={title} size="medium">
          {t("messenger.viewAudience")}
        </Heading>
        <p>{t(accessLabel(room.access, room.kind))}</p>
        {room.access === "workspace" && <p>{t("messenger.joinedOnly")}</p>}
        {open && (
          <MessengerTeamComparison
            members={context.conversation.members}
            access={context.conversation.access}
            scope={scope}
          />
        )}
        <ul className="messenger-audience-list">
          {room.members.slice(0, shown).map((member) => (
            <li key={member.id}>
              <span>{member.name}</span>
              <small className="t-caption">{member.email || member.id}</small>
              {member.external && (
                <Badge tone="warning">{t("messenger.externalMember")}</Badge>
              )}
              {member.bot && (
                <Badge tone="warning">{t("messenger.appMember")}</Badge>
              )}
              {!member.active && (
                <Badge tone="warning">{t("messenger.inactiveMember")}</Badge>
              )}
            </li>
          ))}
        </ul>
        {shown < room.members.length && (
          <Button onClick={() => Shown((value) => value + 100)}>
            {t("messenger.more")}
          </Button>
        )}
        {changed && (
          <Button
            variant="primary"
            disabled={!room.audience_known || room.external}
            onClick={() => {
              onReview();
              Open(false);
            }}
          >
            {t("messenger.useAudience")}
          </Button>
        )}
        <Button onClick={() => Open(false)}>{t("common.close")}</Button>
      </Modal>
    </>
  );
}

function accessLabel(access: string | undefined, kind: string) {
  switch (access) {
    case "workspace":
      return "messenger.accessWorkspace";
    case "team":
      return "messenger.accessTeam";
    case "private":
      return "messenger.accessPrivate";
    case "participants":
      return "messenger.accessParticipants";
    default:
      return kind === "channel"
        ? "messenger.accessUnknown"
        : "messenger.accessParticipants";
  }
}
