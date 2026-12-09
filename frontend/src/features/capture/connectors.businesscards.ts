// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type LucideIcon, MessageCircle, MessagesSquare } from "lucide-react";
import type { MessageKey } from "../../i18n/en";
import type { CustomerChannel } from "./connectors.addchannel.model";
import type { BusinessProvider } from "./connectors.businessapi";

// The card's Set up opens the same guided steps as Add customer channel, so a
// provider's setup has one order and one set of instructions.
export const PROVIDER_CHANNEL: Readonly<
  Record<BusinessProvider, CustomerChannel>
> = {
  whatsapp: "whatsapp",
  "zalo-oa": "zalo",
};

/** What each provider's channel card shows before it holds an account. */
export const PROVIDER_CARD: Readonly<
  Record<
    BusinessProvider,
    Readonly<{
      mark: LucideIcon;
      intro: MessageKey;
      empty: MessageKey;
      emptyFact: MessageKey;
    }>
  >
> = {
  whatsapp: {
    mark: MessageCircle,
    intro: "connectors.channel.whatsappIntro",
    empty: "connectors.channel.whatsappNumber",
    emptyFact: "connectors.channel.whatsappFact",
  },
  "zalo-oa": {
    mark: MessagesSquare,
    intro: "connectors.channel.zaloIntro",
    empty: "connectors.channel.zaloName",
    emptyFact: "connectors.channel.zaloFact",
  },
};
