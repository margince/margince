// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import type { MessageKey } from "../../i18n/en";
import { problemCodeOf, problemStatus, unwrap } from "../../lib/problem";
import { channelConnectionsNotConfigured } from "./channelconfiguration";

export type BusinessProvider = "whatsapp" | "zalo-oa";
export type BusinessAccount = Pick<
  components["schemas"]["ZaloOAConnection"],
  | "id"
  | "status"
  | "captureEnabled"
  | "readerTeamId"
  | "mailVisibility"
  | "webhookUrl"
  | "lastReceivedAt"
  | "lastProcessedAt"
  | "lastErrorClass"
  | "refusedDeliveries"
  | "refusedSince"
  | "failedMediaDownloads"
  | "failedMediaSince"
  | "lastFailedMediaActivityId"
  | "lastEchoAt"
> &
  Pick<
    Partial<components["schemas"]["WhatsAppConnection"]>,
    "webhookVerifiedAt" | "tokenWarnsAt" | "signupKind"
  > &
  Partial<ZaloHealth> & { name: string };
/** What only a Zalo OA reports: its token renewal and its colleague batches. */
export type ZaloHealth = Pick<
  components["schemas"]["ZaloOAConnection"],
  | "tokenExpiresAt"
  | "tokenRenewsAt"
  | "lastRenewedAt"
  | "tokenRenewalRefusal"
  | "heldColleagueBatches"
  | "expiredColleagueBatches"
>;
// The typed fields only; createBusinessAccount sets `verify` itself.
export type BusinessDraft = Omit<
  components["schemas"]["CreateWhatsAppConnectionRequest"],
  "verify"
> &
  components["schemas"]["CreateZaloOAConnectionRequest"];
export const blankBusinessDraft: BusinessDraft = {
  readerTeamId: "",
  wabaId: "",
  phoneNumberId: "",
  displayPhoneNumber: "",
  accessToken: "",
  appSecret: "",
  oaId: "",
  appId: "",
  displayName: "",
  oaSecretKey: "",
  refreshToken: "",
};
// The refusal sentence names the secret each provider signs its webhook with.
export const businessRefusalCopy = {
  whatsapp: "connectors.business.refusedWhatsApp",
  "zalo-oa": "connectors.business.refusedZalo",
} as const satisfies Record<BusinessProvider, string>;
export const businessTitles: Record<BusinessProvider, MessageKey> = {
  whatsapp: "connectors.business.whatsapp",
  "zalo-oa": "connectors.business.zalo",
};
// Only WhatsApp has a webhook verification token for a replacement to keep.
export const businessReplaceHelp: Record<BusinessProvider, MessageKey> = {
  whatsapp: "connectors.business.replaceHelpWhatsApp",
  "zalo-oa": "connectors.business.replaceHelpZalo",
};
type CredentialField = {
  key: keyof BusinessDraft;
  label: MessageKey;
  hint?: MessageKey;
  secret?: boolean;
};
const access: CredentialField = {
  key: "accessToken",
  label: "connectors.business.accessToken",
  secret: true,
};
const appSecret: CredentialField = {
  key: "appSecret",
  label: "connectors.business.appSecret",
  secret: true,
};
export const businessFields: Record<
  BusinessProvider,
  readonly CredentialField[]
> = {
  // The number is picked from Meta's list of the account, not typed.
  whatsapp: [
    {
      key: "wabaId",
      label: "connectors.business.wabaId",
      hint: "connectors.business.wabaIdHint",
    },
    { ...access, hint: "connectors.business.metaAccessTokenHint" },
    { ...appSecret, hint: "connectors.business.metaAppSecretHint" },
  ],
  // Zalo asks for two IDs and two secrets that are easy to mix up, so each
  // says where it comes from. They follow the order the setup steps reach them.
  "zalo-oa": [
    {
      key: "appId",
      label: "connectors.business.appId",
      hint: "connectors.business.zaloAppIdHint",
    },
    { ...appSecret, hint: "connectors.business.zaloAppSecretHint" },
    {
      key: "oaSecretKey",
      label: "connectors.business.oaSecretKey",
      hint: "connectors.business.oaSecretKeyHint",
      secret: true,
    },
    {
      key: "oaId",
      label: "connectors.business.oaId",
      hint: "connectors.business.oaIdHint",
    },
    { ...access, hint: "connectors.business.zaloTokenHint" },
    {
      key: "refreshToken",
      label: "connectors.business.refreshToken",
      hint: "connectors.business.zaloRefreshTokenHint",
      secret: true,
    },
    {
      key: "displayName",
      label: "connectors.business.name",
      hint: "connectors.business.nameHint",
    },
  ],
};

/** The cache key every reader of one provider's accounts shares. */
export function businessAccountsKey(provider: BusinessProvider) {
  return ["business-accounts", provider] as const;
}

/** An installation's accounts of one provider. `webhookUrl` is Zalo's, which
 *  the list gives before any account is connected, with when a check last
 *  reached it, or that the moment could not be read. */
export type BusinessAccountList = Readonly<{
  notConfigured: boolean;
  data: BusinessAccount[];
  webhookUrl?: string;
  webhookReachedAt?: string | null;
  webhookReachedUnread?: boolean;
}>;

/** One provider's accounts, under the key every reader of them shares.
 *  `refetchInterval` is the caller's: a list on screen polls, a check does not. */
export function useBusinessAccounts(
  provider: BusinessProvider,
  options: Readonly<{ enabled?: boolean; refetchInterval?: number }> = {},
) {
  return useQuery({
    queryKey: businessAccountsKey(provider),
    queryFn: () => listBusinessAccounts(provider),
    ...options,
  });
}

export async function listBusinessAccounts(
  provider: BusinessProvider,
): Promise<BusinessAccountList> {
  try {
    return { notConfigured: false, ...(await readBusinessAccounts(provider)) };
  } catch (error) {
    if (
      channelConnectionsNotConfigured(
        problemStatus(error),
        problemCodeOf(error),
      )
    )
      return { notConfigured: true, data: [] };
    throw error;
  }
}

async function readBusinessAccounts(
  provider: BusinessProvider,
): Promise<Omit<BusinessAccountList, "notConfigured">> {
  if (provider === "whatsapp") {
    const list = unwrap(await api.GET("/channel-connections/whatsapp"));
    return {
      data: list.data.map((row) => ({ ...row, name: row.displayPhoneNumber })),
    };
  }
  const list = unwrap(await api.GET("/channel-connections/zalo-oa"));
  return {
    data: list.data.map((row) => ({ ...row, name: row.displayName })),
    webhookUrl: list.webhookUrl,
    webhookReachedAt: list.webhookReachedAt,
    webhookReachedUnread: list.webhookReachedUnread,
  };
}

export type WhatsAppNumber = components["schemas"]["WhatsAppPhoneNumber"];
export type WhatsAppSetup = components["schemas"]["WhatsAppSetupResult"];

export async function findWhatsAppNumbers(
  wabaId: string,
  accessToken: string,
): Promise<WhatsAppNumber[]> {
  return unwrap(
    await api.POST("/channel-connections/whatsapp/phone-numbers", {
      body: { wabaId, accessToken },
      cache: "no-store",
    }),
  ).data;
}

export type ZaloSetup = components["schemas"]["ZaloOASetupResult"];

/** Renews a connected OA's tokens now and reads the OA they open. */
export async function checkZaloSetup(id: string): Promise<ZaloSetup> {
  return unwrap(
    await api.POST("/channel-connections/zalo-oa/{id}/setup", {
      params: { path: { id } },
    }),
  );
}

export async function checkWhatsAppSetup(id: string): Promise<WhatsAppSetup> {
  return unwrap(
    await api.POST("/channel-connections/whatsapp/{id}/setup", {
      params: { path: { id } },
    }),
  );
}

/** What a connect answers: the new account, and what its setup needs. */
export type CreatedBusinessAccount = Readonly<{
  id: string;
  verifyToken?: string;
  webhookUrl?: string;
  setup?: WhatsAppSetup;
  /** The Zalo OA the tokens open, by Zalo's name for it, or by its id when
   *  Zalo answered no name. */
  officialAccount?: string;
}>;

/** The verify token of a connected number, which only an admin may read. */
export async function revealWhatsAppVerifyToken(id: string): Promise<string> {
  return unwrap(
    await api.GET("/channel-connections/whatsapp/{id}/verification", {
      params: { path: { id } },
      cache: "no-store",
    }),
  ).verifyToken;
}

function createdWhatsApp(
  created: components["schemas"]["WhatsAppConnectionCreated"],
): CreatedBusinessAccount {
  return {
    id: created.connection.id,
    verifyToken: created.verifyToken,
    webhookUrl: created.connection.webhookUrl,
    setup: created.setup,
  };
}

export async function createBusinessAccount(
  provider: BusinessProvider,
  draft: BusinessDraft,
): Promise<CreatedBusinessAccount> {
  if (provider === "whatsapp") {
    const {
      readerTeamId,
      wabaId,
      phoneNumberId,
      displayPhoneNumber,
      accessToken,
      appSecret,
    } = draft;
    return createdWhatsApp(
      unwrap(
        await api.POST("/channel-connections/whatsapp", {
          body: {
            readerTeamId,
            wabaId,
            phoneNumberId,
            displayPhoneNumber,
            accessToken,
            appSecret,
            verify: true,
          },
        }),
      ),
    );
  }
  const {
    readerTeamId,
    oaId,
    appId,
    displayName,
    accessToken,
    refreshToken,
    appSecret,
    oaSecretKey,
  } = draft;
  const created = unwrap(
    await api.POST("/channel-connections/zalo-oa", {
      body: {
        readerTeamId,
        oaId,
        appId,
        displayName,
        accessToken,
        refreshToken,
        appSecret,
        oaSecretKey,
      },
    }),
  );
  return {
    id: created.id,
    webhookUrl: created.webhookUrl,
    officialAccount: created.oaName ?? created.oaId,
  };
}

export async function disconnectBusinessAccount(
  provider: BusinessProvider,
  id: string,
) {
  unwrap(
    await api.DELETE(
      provider === "whatsapp"
        ? "/channel-connections/whatsapp/{id}"
        : "/channel-connections/zalo-oa/{id}",
      {
        params: { path: { id } },
      },
    ),
  );
}

export async function changeBusinessVisibility(
  provider: BusinessProvider,
  id: string,
  mail_visibility: "held" | "shared",
  readerTeamId?: string,
) {
  return unwrap(
    await api.PATCH(
      provider === "whatsapp"
        ? "/channel-connections/whatsapp/{id}/visibility"
        : "/channel-connections/zalo-oa/{id}/visibility",
      {
        params: { path: { id } },
        body: { mail_visibility, confirm: true, readerTeamId },
      },
    ),
  );
}

export async function replaceBusinessCredentials(
  provider: BusinessProvider,
  id: string,
  draft: BusinessDraft,
) {
  if (provider === "whatsapp") {
    return unwrap(
      await api.PATCH("/channel-connections/whatsapp/{id}/credentials", {
        params: { path: { id } },
        body: { accessToken: draft.accessToken, appSecret: draft.appSecret },
      }),
    );
  }
  return unwrap(
    await api.PATCH("/channel-connections/zalo-oa/{id}/credentials", {
      params: { path: { id } },
      body: {
        accessToken: draft.accessToken,
        refreshToken: draft.refreshToken,
        appSecret: draft.appSecret,
        oaSecretKey: draft.oaSecretKey,
      },
    }),
  );
}

export type WhatsAppSignupNumber =
  components["schemas"]["WhatsAppSignupNumber"];

/** Starts Embedded Signup and answers the Meta login page to open. */
export async function startWhatsAppSignup(
  coexistence: boolean,
): Promise<string> {
  return unwrap(
    await api.POST("/channel-connections/whatsapp/signup", {
      body: { coexistence },
    }),
  ).authorize_url;
}

export async function listWhatsAppSignupNumbers(): Promise<
  WhatsAppSignupNumber[]
> {
  return unwrap(
    await api.GET("/channel-connections/whatsapp/signup/numbers", {
      cache: "no-store",
    }),
  ).data;
}

/** Connects the number picked after Meta's login, answered as any connect
 *  is, so the steps go on with the new account. A number connected already is
 *  renewed in place and keeps its readers, so it sends no team. */
export async function completeWhatsAppSignup(
  picked: components["schemas"]["CompleteWhatsAppSignupRequest"],
): Promise<CreatedBusinessAccount> {
  return createdWhatsApp(
    unwrap(
      await api.POST("/channel-connections/whatsapp/signup/connect", {
        body: picked,
      }),
    ),
  );
}
