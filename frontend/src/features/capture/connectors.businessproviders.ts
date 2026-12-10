// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { LucideIcon } from "lucide-react";
import { MessageCircle, MessagesSquare } from "lucide-react";
import type { ComponentType } from "react";
import type { MessageKey } from "../../i18n/en";
import type { CustomerChannel } from "./connectors.addchannel.model";
import type {
  BusinessAccount,
  BusinessProvider,
} from "./connectors.businessapi";
import { WhatsAppCheckDialog } from "./connectors.whatsappsetup";
import { ZaloCheckDialog } from "./connectors.zalocheck";

// The card's Set up opens the same guided steps as Add customer channel, so a
// provider's setup has one order and one set of instructions.
export const PROVIDER_CHANNEL: Readonly<
  Record<BusinessProvider, CustomerChannel>
> = {
  whatsapp: "whatsapp",
  "zalo-oa": "zalo",
};

export type CheckDialog = ComponentType<
  Readonly<{ account: BusinessAccount; onClose: () => void }>
>;

// Check setup asks the provider about the account again. Zalo's check renews
// the tokens, which only a connected account still can.
export const PROVIDER_CHECK: Readonly<
  Record<
    BusinessProvider,
    (account: BusinessAccount) => CheckDialog | undefined
  >
> = {
  whatsapp: () => WhatsAppCheckDialog,
  "zalo-oa": (account) =>
    account.status === "connected" ? ZaloCheckDialog : undefined,
};

// Meta's refusal of a WhatsApp token is the one cause the row knows; a Zalo OA
// says why in its renewal refusal.
export const PROVIDER_REAUTH: Readonly<
  Record<BusinessProvider, MessageKey | undefined>
> = {
  whatsapp: "connectors.whatsapp.tokenRefused",
  "zalo-oa": undefined,
};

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
