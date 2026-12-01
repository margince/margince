import type { components } from "../../api/schema";
import type { DetailRow } from "../../design-system/recorddetails";
import type { Translator } from "../../i18n";

type Contact = components["schemas"]["Contact"];

export function channelIdentityRows(
  contact: Contact,
  t: Translator,
): DetailRow[] {
  return (contact.channel_identities ?? []).flatMap((identity) => {
    const id = identity.customer_id;
    const scope = identity.account_scope;
    const key = JSON.stringify([identity.provider, scope, id]);
    switch (identity.provider) {
      case "telegram":
        return [
          {
            key,
            term: t("contact.channel.telegramId"),
            value: id,
            block: true,
          },
          ...(identity.username
            ? [
                {
                  key: `${key}-username`,
                  term: t("contact.channel.telegramUsername"),
                  value: `@${identity.username}`,
                  block: true,
                },
              ]
            : []),
        ];
      case "whatsapp":
        return [
          {
            key,
            term: t(
              scope
                ? "contact.channel.whatsappScopedId"
                : "contact.channel.whatsappId",
            ),
            value: id,
            block: true,
          },
          ...(scope
            ? [
                {
                  key: `${key}-scope`,
                  term: t("contact.channel.whatsappAccount"),
                  value: scope,
                  block: true,
                },
              ]
            : []),
        ];
      case "zalo_oa":
        return [
          { key, term: t("contact.channel.zaloId"), value: id, block: true },
          ...(scope
            ? [
                {
                  key: `${key}-scope`,
                  term: t("contact.channel.zaloAccount"),
                  value: scope,
                  block: true,
                },
              ]
            : []),
        ];
      default:
        return [];
    }
  });
}
