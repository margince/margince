// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useState } from "react";
import type { components } from "../../api/schema";
import { LinkedInLink } from "../../components/linkedinchip";
import { Badge, Button } from "../../design-system/atoms";
import { ContactLink } from "../../design-system/contactlink";
import { IconAction } from "../../design-system/iconaction";
import {
  Mail,
  MessageCircle,
  MessageSquare,
  Phone,
} from "../../design-system/icons";
import { ProviderMark } from "../../design-system/provider-mark";
import { ReachEmail } from "../../design-system/reachemail";
import type { DetailRow } from "../../design-system/recorddetails";
import {
  EMAIL_TYPE_LABEL,
  PHONE_TYPE_LABEL,
} from "../../format/contactchannels";
import { groupedPhone, primaryPhone } from "../../format/contacturi";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { messengerOf } from "../../lib/callmessengers";
import { useProviderLabel } from "../../lib/channelproviders";
import { useTransports } from "../../lib/contacttransports";
import { labelFor } from "../../lib/labelfor";
import { BoughtMark, type boughtFields } from "./boughtmarks";
import "./contacthandles.css";

type Contact360 = components["schemas"]["Contact360"];
type Contact = Contact360["contact"];
type Email = NonNullable<Contact["emails"]>[number];
type ContactPhone = NonNullable<Contact["phones"]>[number];
type Bought = ReturnType<typeof boughtFields>;

// Past three of a kind, the column keeps two and folds the rest behind one link.
const FOLD_AFTER = 3;
const SHOWN_FOLDED = 2;

// The one the server reaches them at leads, the rest keep the order they are
// sent in. An archived one is out of service, so the column never offers it.
function liveHandles<T extends Email | ContactPhone>(
  rows: readonly T[] | undefined,
  isLead: (row: T) => boolean,
): T[] {
  const live = (rows ?? []).filter((row) => !row.archived_at);
  return [...live.filter(isLead), ...live.filter((row) => !isLead(row))];
}

/**
 * Addresses, numbers, LinkedIn, then chat channels. Leave `onMessage` out
 * for a reader who may not write, so no chat action draws.
 */
export function useContactReachRows(
  view: Contact360,
  bought: Bought,
  emailMark?: ReactNode,
  onMessage?: (activityId: string) => void,
): DetailRow[] {
  const t = useT();
  const contact = view.contact;
  const record = { entityType: "contact", entityId: contact.id } as const;
  const lead = primaryPhone(contact.phones);
  const emails = useFolded(
    liveHandles(
      contact.emails,
      (row) => row.email === contact.primary_email,
    ).map((row) => ({
      key: `email:${row.id}`,
      term: t("create.email"),
      icon: <Mail />,
      value: <ReachEmail address={row.email} record={record} />,
      meta: (
        <>
          <HandleKind
            kind={t(labelFor(EMAIL_TYPE_LABEL, row.email_type ?? "work"))}
          />
          <BoughtMark
            bought={bought.get(`email:${row.id}`)}
            subject={row.email}
          />
          {row.email === contact.primary_email && emailMark}
        </>
      ),
    })),
  );
  const phones = useFolded(
    liveHandles(contact.phones, (row) => row.id === lead?.id).map((row) => ({
      key: `phone:${row.id}`,
      term: t("create.phone"),
      icon: <Phone />,
      value: <ContactLink kind="phone" value={row.phone} record={record} />,
      meta: (
        <>
          <HandleKind
            kind={t(labelFor(PHONE_TYPE_LABEL, row.phone_type ?? "work"))}
          />
          <BoughtMark
            bought={bought.get(`phone:${row.id}`)}
            subject={row.phone}
          />
        </>
      ),
    })),
  );
  const linkedin =
    typeof contact.social?.linkedin === "string" ? contact.social.linkedin : "";
  const chats = useChatRows(view, onMessage);
  return [
    ...emails,
    ...phones,
    {
      key: "linkedin",
      term: t("contact.page.linkedin"),
      icon: <ProviderMark providerKey="linkedin" />,
      empty: !linkedin,
      value: linkedin && <LinkedInLink href={linkedin} />,
    },
    ...chats,
  ];
}

type ChatHandle = Readonly<{ key: string; provider: string; handle?: string }>;
type ChannelIdentity = NonNullable<Contact["channel_identities"]>[number];

// A scoped id is the network's key under one business account. A reader can
// neither dial nor search it, so its row names the network instead.
function handleOf(identity: ChannelIdentity): string | undefined {
  if (identity.username) return `@${identity.username}`;
  if (identity.account_scope) return undefined;
  if (identity.provider === "whatsapp" && /^\d+$/.test(identity.customer_id)) {
    return groupedPhone(`+${identity.customer_id}`);
  }
  return identity.customer_id;
}

// A handle a reader can use is its own row. A network the contact is known or
// reachable on only by such a key still gets one row naming it.
function chatHandles(contact: Contact): ChatHandle[] {
  const identities = contact.channel_identities ?? [];
  const handled = identities.flatMap((identity) => {
    const handle = handleOf(identity);
    return handle
      ? [
          {
            key: JSON.stringify([
              identity.provider,
              identity.account_scope,
              identity.customer_id,
            ]),
            provider: identity.provider,
            handle,
          },
        ]
      : [];
  });
  const named = new Set(handled.map((identity) => identity.provider));
  const bare = new Set(
    [
      ...identities.map((identity) => identity.provider),
      ...(contact.reachability ?? []).map((channel) => channel.provider),
    ].filter((provider) => !named.has(provider)),
  );
  return [
    ...handled,
    ...[...bare].map((provider) => ({ key: provider, provider })),
  ];
}

function useChatRows(
  view: Contact360,
  onMessage?: (activityId: string) => void,
): DetailRow[] {
  const t = useT();
  const providerLabel = useProviderLabel();
  const transports = useTransports(view);
  const blocked = new Set(
    (view.contact.reachability ?? [])
      .filter((channel) => !channel.reachable)
      .map((channel) => channel.provider),
  );
  return chatHandles(view.contact).map((chat) => {
    const label = providerLabel(chat.provider);
    const anchor = transports.find(
      (each) => each.id === chat.provider,
    )?.anchorId;
    const brand = messengerOf(chat.provider);
    const shown = chat.handle ?? label;
    return {
      key: `chat:${chat.key}`,
      term: label,
      icon: brand ? <ProviderMark providerKey={brand} /> : <MessageCircle />,
      value: (
        <>
          <span title={shown}>{shown}</span>
          {anchor && onMessage && (
            <span className="callaction-chats">
              <IconAction
                inline
                icon={<MessageSquare aria-hidden="true" />}
                label={t("contact.action.messageOn", { transport: label })}
                onClick={() => onMessage(anchor)}
              />
            </span>
          )}
        </>
      ),
      meta: (chat.handle || blocked.has(chat.provider)) && (
        <>
          {chat.handle && <HandleKind kind={label} />}
          {blocked.has(chat.provider) && (
            <Badge job="status" tone="warning">
              {t("contact.reach.notDeliverable")}
            </Badge>
          )}
        </>
      ),
    };
  });
}

// A handle's kind ("Work") on the quiet line under it, beside its marks.
function HandleKind({ kind }: Readonly<{ kind: string }>) {
  return <span className="contacthandle-kind">{kind}</span>;
}

function useFolded(rows: DetailRow[]): DetailRow[] {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [open, setOpen] = useState(false);
  if (rows.length <= FOLD_AFTER) return rows;
  const shown = open ? rows : rows.slice(0, SHOWN_FOLDED);
  const hidden = rows.length - SHOWN_FOLDED;
  const toggle = (
    <Button variant="link" aria-expanded={open} onClick={() => setOpen(!open)}>
      {open
        ? t("contact.handles.fewer")
        : plural("contact.handles.more", hidden, {
            count: formatNumber(hidden, locale),
          })}
    </Button>
  );
  const last = shown.length - 1;
  return shown.map((row, index) =>
    index === last
      ? {
          ...row,
          meta: (
            <>
              {row.meta}
              {toggle}
            </>
          ),
        }
      : row,
  );
}
