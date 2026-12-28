// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  type ReactNode,
  type RefObject,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
} from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/button";
import {
  CopyableRow,
  useClipboardCopy,
} from "../../design-system/clipboardcopy";
import { ErrorLine } from "../../design-system/errorline";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { NewTabMark, OffsiteLink } from "../../design-system/offsitelink";
import {
  Panel,
  PanelBody,
  PanelIntro,
  usePanelTitle,
} from "../../design-system/panel";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import type { Toast } from "../../design-system/toast";
import { messengerUris } from "../../format/contacturi";
import { formatTimeOfDay } from "../../format/format.dates";
import { listFormat } from "../../format/formatters";
import { type Translator, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { useCanOpenSettingsPage } from "../../lib/settingsreach";
import { settingsHref } from "../../lib/settingsrouting";
import { useViewerZone } from "../../lib/viewerzone";
import { isConfirmed, type Step, useChatCode } from "./chatcode";

type Network = components["schemas"]["ChatNetwork"];
type Identity = components["schemas"]["ChatIdentity"];
type IdentityList = components["schemas"]["ChatIdentityList"];
type Started = components["schemas"]["ChatVerificationStarted"];

const NETWORKS: readonly { network: Network; label: MessageKey }[] = [
  { network: "whatsapp", label: "account.chatWhatsapp" },
  { network: "telegram", label: "account.chatTelegram" },
  { network: "zalo", label: "account.chatZalo" },
];

const QUERY_KEY = ["me", "chat-identities"];

function useChatIdentities() {
  return useQuery({
    queryKey: QUERY_KEY,
    refetchInterval: (query) =>
      query.state.data?.data.some((row) => row.expires_at) ? 3000 : false,
    queryFn: async () =>
      unwrap(await api.GET("/me/chat-identities")) satisfies IdentityList,
  });
}

/** Puts what a write just answered into the list. The refetch that follows
 *  drops a read already running, which may carry the state before the write. */
function useWrittenIdentity() {
  const client = useQueryClient();
  return (network: Network, row: Identity | null) => {
    client.setQueryData<IdentityList>(
      QUERY_KEY,
      (list) =>
        list && {
          ...list,
          data: [
            ...list.data.filter((other) => other.network !== network),
            ...(row ? [row] : []),
          ],
        },
    );
    void client.invalidateQueries({ queryKey: QUERY_KEY });
  };
}

function useStart(onStarted: (started: Started) => void) {
  const written = useWrittenIdentity();
  return useMutation({
    mutationFn: async (network: Network) =>
      unwrap(
        await api.POST("/me/chat-identities/{network}", {
          params: { path: { network } },
        }),
      ),
    onSuccess: (started, network) => {
      written(network, { network, expires_at: started.expires_at });
      onStarted(started);
    },
  });
}

type Removal = Readonly<{
  network: Network;
  /** Cancel drops only the code. Remove forgets the confirmed account too. */
  said: "account.chatCanceled" | "account.chatRemoved";
}>;

const REMOVAL_OFFERED: Partial<Record<Step, Removal["said"]>> = {
  code: "account.chatCanceled",
  waiting: "account.chatCanceled",
  confirmed: "account.chatRemoved",
};

/** Answers the account left confirmed, or null when nothing is left. */
async function removeOrCancel({ network, said }: Removal) {
  const params = { path: { network } };
  if (said === "account.chatRemoved") {
    unwrap(await api.DELETE("/me/chat-identities/{network}", { params }));
    return null;
  }
  const left = unwrap(
    await api.DELETE("/me/chat-identities/{network}/code", { params }),
  );
  return isConfirmed(left) ? left : null;
}

function useRemove(toast: Toast, onRemoved: () => void) {
  const t = useT();
  const written = useWrittenIdentity();
  return useMutation({
    mutationFn: removeOrCancel,
    onSuccess: (left, { network, said }) => {
      written(network, left);
      // The code arrived before the cancel, so the row's own toast says so.
      if (left) return;
      onRemoved();
      toast.show(t(said));
    },
  });
}

/** Says once that a code asked for here arrived. An account that was already
 *  confirmed when the page opened is no news. */
function useConfirmedToast(step: Step, message: string, toast: Toast) {
  const awaited = useRef(false);
  useEffect(() => {
    if (step === "confirmed" && awaited.current) toast.show(message);
    // The list may report late that a code sent just before its end was accepted.
    if (step !== "expired") {
      awaited.current = step === "code" || step === "waiting";
    }
  }, [step, message, toast]);
}

/** A step takes the focused control with it. Focus goes to the row's next one,
 *  or to the panel's title once confirmed, where the next one is Remove. */
function useRowFocus(step: Step) {
  const row = useRef<HTMLDivElement>(null);
  const lostFocus = useRef(false);
  const panelTitle = usePanelTitle();
  useLayoutEffect(() => {
    if (!lostFocus.current) return;
    lostFocus.current = false;
    if (document.activeElement !== document.body) return;
    const next =
      step === "confirmed"
        ? panelTitle()
        : row.current?.querySelector<HTMLElement>("button");
    next?.focus();
  });
  return {
    row,
    onFocusLost: () => {
      lostFocus.current = true;
    },
  };
}

/** Keyed by step, so it unmounts while focus is still on the leaving control. */
function StepFocus({
  row,
  onFocusLost,
}: Readonly<{ row: RefObject<HTMLElement | null>; onFocusLost: () => void }>) {
  useFocusHandoff(row, () => {
    onFocusLost();
    return null;
  });
  return null;
}

function ChatIdentityRow({
  network,
  label,
  identity,
  accounts,
  toast,
}: Readonly<{
  network: Network;
  label: MessageKey;
  identity: Identity | undefined;
  /** The company accounts a code can be sent to, by their public labels. */
  accounts: readonly string[];
  toast: Toast;
}>) {
  const t = useT();
  const name = t(label);
  const { code, step, keep, drop } = useChatCode(identity);
  const start = useStart(keep);
  const remove = useRemove(toast, drop);
  const { row, onFocusLost } = useRowFocus(step);
  useConfirmedToast(
    step,
    t("account.chatConfirmedToast", { network: name }),
    toast,
  );
  const line = useStepLine({
    network,
    name,
    step,
    accounts,
    until: identity?.expires_at,
  });
  const lineId = useId();
  const describedBy = line === undefined ? undefined : lineId;
  // A refusal is news only while the row still offers the verb it refused.
  const removeRefused =
    remove.variables?.said === REMOVAL_OFFERED[step] ? remove.error : null;
  const startRefused = step === "confirmed" ? null : start.error;
  const failure = removeRefused ?? startRefused;

  const getCodeButton = (
    verb: "account.chatGetCode" | "account.chatGetNewCode",
  ) =>
    accounts.length > 0 && (
      <Button
        key={verb}
        variant="ghost"
        pending={start.isPending}
        waiting={remove.isPending}
        aria-label={t("table.rowVerb", { verb: t(verb), name })}
        aria-describedby={describedBy}
        onClick={() => {
          remove.reset();
          start.mutate(network);
        }}
      >
        {t(verb)}
      </Button>
    );
  const removeButton = (
    verb: "account.chatCancel" | "account.chatRemove",
    said: Removal["said"],
  ) => (
    <Button
      key={verb}
      variant="ghost"
      pending={remove.isPending}
      waiting={start.isPending}
      aria-label={t("table.rowVerb", { verb: t(verb), name })}
      onClick={() => {
        start.reset();
        remove.mutate({ network, said });
      }}
    >
      {t(verb)}
    </Button>
  );
  const cancel = removeButton("account.chatCancel", "account.chatCanceled");
  const actions: Record<Step, ReactNode> = {
    none: getCodeButton("account.chatGetCode"),
    expired: getCodeButton("account.chatGetCode"),
    // Its Cancel stands beside the code, on the line under the text.
    code: undefined,
    waiting: (
      <>
        {getCodeButton("account.chatGetNewCode")}
        {cancel}
      </>
    ),
    confirmed: removeButton("account.chatRemove", "account.chatRemoved"),
  };

  return (
    <div ref={row}>
      <StepFocus key={step} row={row} onFocusLost={onFocusLost} />
      <ProviderRow
        mark={<ProviderMark providerKey={network} />}
        name={name}
        status={statusOf(step, t)}
        account={identity?.account_hint}
        facts={line === undefined ? undefined : <span id={lineId}>{line}</span>}
        action={actions[step]}
      >
        {code !== null || failure ? (
          <>
            {code !== null && (
              <ChatCode
                code={code}
                name={name}
                describedBy={describedBy}
                verbs={
                  <>
                    <OpenMessenger
                      name={name}
                      href={chatForCode(network, accounts, code)}
                    />
                    {cancel}
                  </>
                }
              />
            )}
            <ErrorLine>
              {failure
                ? problemMessageOf(failure, t, t("account.chatFailed"))
                : undefined}
            </ErrorLine>
          </>
        ) : undefined}
      </ProviderRow>
    </div>
  );
}

function statusOf(step: Step, t: Translator) {
  if (step === "confirmed") {
    return {
      tone: "success",
      label: t("account.chatStatusConfirmed"),
    } as const;
  }
  if (step === "code" || step === "waiting") {
    return {
      tone: "default",
      label: t("account.chatStatusWaiting"),
      live: true,
    } as const;
  }
  return undefined;
}

/** What the row asks of the account holder now, if anything. */
function useStepLine({
  network,
  name,
  step,
  accounts,
  until,
}: Readonly<{
  network: Network;
  name: string;
  step: Step;
  accounts: readonly string[];
  until: string | undefined;
}>): string | undefined {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (step === "confirmed") {
    return network === "zalo" ? t("account.chatZaloSubmissionHelp") : undefined;
  }
  if (accounts.length === 0) {
    return t("account.chatNoCompanyAccount", { network: name });
  }
  if (step === "expired") return t("account.chatExpired");
  const to = listFormat(locale, { type: "disjunction" }).format(accounts);
  if (step === "none" || until === undefined) {
    return t("account.chatSendTo", { accounts: to });
  }
  return t(step === "code" ? "account.chatCode" : "account.chatWaiting", {
    network: name,
    accounts: to,
    time: formatTimeOfDay(until, locale, zone),
  });
}

const BOT_USERNAME = /^@(\w+)$/;

/** The chat with a company account that takes the code. WhatsApp shows the code
 *  before it is sent. Telegram would send it unseen, so its address holds none.
 *  Zalo has no such address, and a label may not be one. */
function chatForCode(
  network: Network,
  accounts: readonly string[],
  code: string,
): string | undefined {
  for (const account of accounts) {
    if (network === "whatsapp") {
      const chat = messengerUris(account)?.whatsapp;
      if (chat) return `${chat}?text=${encodeURIComponent(code)}`;
    }
    const bot = BOT_USERNAME.exec(account)?.[1];
    if (network === "telegram" && bot) {
      return `https://t.me/${bot}`;
    }
  }
  return undefined;
}

function OpenMessenger({
  name,
  href,
}: Readonly<{ name: string; href: string | undefined }>) {
  const t = useT();
  if (href === undefined) return null;
  return (
    <OffsiteLink className="btn btn-ghost" href={href}>
      {t("account.chatOpen", { network: name })}
      <NewTabMark />
    </OffsiteLink>
  );
}

/** The one-time code, copied rather than typed so a misread letter cannot
 *  spend the ten minutes. */
function ChatCode({
  code,
  name,
  describedBy,
  verbs,
}: Readonly<{
  code: string;
  name: string;
  describedBy: string | undefined;
  verbs: ReactNode;
}>) {
  const t = useT();
  const copy = useClipboardCopy(code, {
    copy: t("account.chatCodeCopy"),
    copied: t("account.chatCodeCopied"),
    remedy: t("account.chatCodeCopyFailed"),
  });
  return (
    <CopyableRow
      compact
      text={code}
      label={t("table.rowVerb", { verb: t("account.chatCodeLabel"), name })}
      copy={copy}
      button={{
        name: t("table.rowVerb", { verb: copy.label, name }),
        describedBy,
      }}
      action={verbs}
    />
  );
}

/** Account page card: which of your own chat accounts you forward customer
 *  messages from. It verifies the forwarder; it never connects your chats. */
export function ChatIdentitiesPanel({ toast }: Readonly<{ toast: Toast }>) {
  const t = useT();
  const query = useChatIdentities();
  const setsUpCompanyAccounts = useCanOpenSettingsPage("integrations");
  return (
    <Panel
      title={t("account.chatGroup")}
      titleAction={
        setsUpCompanyAccounts && (
          <Button
            variant="link"
            onClick={() => navigate(settingsHref("integrations", "telegram"))}
          >
            {t("account.chatAdminOpen")}
          </Button>
        )
      }
    >
      <PanelBody>
        <PanelIntro>{t("account.chatGroupHelp")}</PanelIntro>
        {/* `keep`: a failed refresh leaves a code being confirmed on screen. */}
        <QueryStates query={query} pendingLabel={t("account.chatGroup")} keep>
          <ProviderList verbsAtEnd>
            {NETWORKS.map((entry) => (
              <ChatIdentityRow
                key={entry.network}
                {...entry}
                identity={query.data?.data.find(
                  (identity) => identity.network === entry.network,
                )}
                accounts={(query.data?.company_accounts ?? [])
                  .filter((account) => account.network === entry.network)
                  .map((account) => account.label)}
                toast={toast}
              />
            ))}
          </ProviderList>
        </QueryStates>
      </PanelBody>
    </Panel>
  );
}
