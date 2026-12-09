// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { NewTabMark, OffsiteLink } from "../../design-system/offsitelink";
import { formatActivityWhen } from "../../format/activitywhen";
import { type Translator, useLocale, useT } from "../../i18n";
import { useChannelReply } from "../../lib/channelreply";
import { useViewerZone } from "../../lib/viewerzone";
import { sentenceTitled } from "../../lib/worklistcopy";
import { type WorklistItem, worklistKey } from "./worklist.queries";

export function businessReplyTitle(item: WorklistItem, t: Translator) {
  const customer = item.subject?.label;
  if (item.business_reply && customer) {
    return { ...item, title: t("worklist.businessReply.title", { customer }) };
  }
  return sentenceTitled(item);
}

export function BusinessReplyLine({
  item,
  href,
  density,
}: Readonly<{ item: WorklistItem; href?: string; density?: "compact" }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const queryClient = useQueryClient();
  const ChannelReply = useChannelReply();
  const reply = item.business_reply;
  if (!reply || density === "compact") return null;
  const customer =
    item.subject?.type === "contact" ? item.subject.id : undefined;
  const provider = businessProviderName(reply.provider, t);
  const when = formatActivityWhen(reply.received_at, "instant", locale, zone);
  return (
    <>
      <p className="t-caption">
        {t("worklist.businessReply.account", {
          provider,
          account: reply.account,
        })}{" "}
        · {when}
      </p>
      {reply.preview && <p>{reply.preview}</p>}
      {ChannelReply && reply.reply && customer && (
        <div>
          <ChannelReply
            activityId={reply.reply.anchor_id}
            kind="message"
            channelProvider={reply.provider}
            entityType="contact"
            entityId={customer}
            contactId={customer}
            businessReply={reply.reply}
            onSent={() =>
              void queryClient.invalidateQueries({ queryKey: worklistKey })
            }
          />
        </div>
      )}
      {href && (
        <div>
          <a className="link-button" href={href}>
            {t("worklist.businessReply.history")}
          </a>
        </div>
      )}
      {reply.native_url && (
        <div>
          <OffsiteLink href={reply.native_url}>
            {t("worklist.businessReply.native", { provider })}
            <NewTabMark size={14} />
          </OffsiteLink>
        </div>
      )}
    </>
  );
}

function businessProviderName(provider: string, t: Translator): string {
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
