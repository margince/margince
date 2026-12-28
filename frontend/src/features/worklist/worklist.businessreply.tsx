// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { formatActivityWhen } from "../../format/activitywhen";
import type { Translator } from "../../i18n";
import { useChannelReply } from "../../lib/channelreply";
import { sentenceTitled } from "../../lib/worklistcopy";
import type { WorkWords } from "../../lib/workrow";
import { type WorklistItem, worklistKey } from "./worklist.queries";

export function businessReplyTitle(item: WorklistItem, t: Translator) {
  const customer = item.subject?.label;
  if (item.business_reply && customer) {
    return { ...item, title: t("worklist.businessReply.title", { customer }) };
  }
  return sentenceTitled(item);
}

/** The account a customer's chat came in on, and when, for the row's second line. */
export function businessReplyAccount(
  item: WorklistItem,
  { t, locale, zone }: WorkWords,
): string | undefined {
  const reply = item.business_reply;
  if (!reply) return undefined;
  const account = t("worklist.businessReply.account", {
    provider: businessProviderName(reply.provider, t),
    account: reply.account,
  });
  return `${account} · ${formatActivityWhen(reply.received_at, "instant", locale, zone)}`;
}

/** Whether Reply can go out as the linked account from this row. */
export function answersChat(item: WorklistItem): boolean {
  return (
    Boolean(item.business_reply?.reply) && item.subject?.type === "contact"
  );
}

/** Reply to the customer's chat, sent as the linked account. */
export function BusinessReplyVerb({ item }: Readonly<{ item: WorklistItem }>) {
  const queryClient = useQueryClient();
  const channelReply = useChannelReply();
  const reply = item.business_reply;
  const customer =
    item.subject?.type === "contact" ? item.subject.id : undefined;
  if (!channelReply || !reply?.reply || !customer) return null;
  return channelReply({
    activityId: reply.reply.anchor_id,
    kind: "message",
    channelProvider: reply.provider,
    entityType: "contact",
    entityId: customer,
    contactId: customer,
    businessReply: reply.reply,
    onSent: () => void queryClient.invalidateQueries({ queryKey: worklistKey }),
  });
}

export function businessProviderName(provider: string, t: Translator): string {
  switch (provider) {
    case "telegram":
      return t("connectors.tgbiz.title");
    case "whatsapp":
      return t("connectors.business.whatsapp");
    case "zalo_oa":
      return t("connectors.business.zalo");
    default:
      return provider;
  }
}
