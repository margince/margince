// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  type ReactNode,
  type RefObject,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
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
import { formatTimeOfDay } from "../../format/format.dates";
import { useNow } from "../../format/now";
import { type Translator, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { useCanOpenSettingsPage } from "../../lib/settingsreach";
import { settingsHref } from "../../lib/settingsrouting";
import { useViewerZone } from "../../lib/viewerzone";

type Network = components["schemas"]["ChatNetwork"];
type Identity = components["schemas"]["ChatIdentity"];
type Started = components["schemas"]["ChatVerificationStarted"];

/** Where one network stands: `code` is shown in this tab, `waiting` was asked
 *  for before a reload or in another tab. */
type Step = "none" | "code" | "waiting" | "expired" | "confirmed";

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
      query.state.data?.some((row) => row.expires_at) ? 3000 : false,
    queryFn: async () =>
      unwrap(await api.GET("/me/chat-identities")).data satisfies Identity[],
  });
}

/** Puts what a write just answered into the list. The refetch that follows
 *  drops a read already running, which may carry the state before the write. */
function useWrittenIdentity() {
  const client = useQueryClient();
  return (network: Network, row: Identity | null) => {
    client.setQueryData<Identity[]>(QUERY_KEY, (rows = []) => [
      ...rows.filter((other) => other.network !== network),
      ...(row ? [row] : []),
    ]);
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
  /** Cancel and Remove are one write, told apart by what they confirm. */
  said: "account.chatCanceled" | "account.chatRemoved";
}>;

function useRemove(toast: Toast, onRemoved: () => void) {
  const t = useT();
  const written = useWrittenIdentity();
  return useMutation({
    mutationFn: async ({ network }: Removal) =>
      unwrap(
        await api.DELETE("/me/chat-identities/{network}", {
          params: { path: { network } },
        }),
      ),
    onSuccess: (_, { network, said }) => {
      written(network, null);
      onRemoved();
      toast.show(t(said));
    },
  });
}

/** The code this tab asked for, never put in the query cache, and the step its
 *  network is at. A late code is filed as a customer message, so it goes on time. */
function useChatCode(identity: Identity | undefined) {
  const [kept, setKept] = useState<Started | "expired" | "canceled" | null>(
    null,
  );
  const confirmed = identity?.account_hint !== undefined;
  const until = confirmed ? undefined : identity?.expires_at;
  const started = typeof kept === "string" ? null : kept;
  const now = useNow(until !== undefined || started !== null ? 1000 : 0);
  // The list loses the row a moment after the cancel lands.
  const waiting =
    kept !== "canceled" && until !== undefined && now < Date.parse(until);
  const ended = started?.expires_at ?? until;
  if (kept === "expired") {
    if (waiting || confirmed) setKept(null);
  } else if (kept === "canceled") {
    if (until === undefined) setKept(null);
  } else if (ended !== undefined && now >= Date.parse(ended)) {
    setKept("expired");
  }
  const code =
    waiting && started && Date.parse(started.expires_at) === Date.parse(until)
      ? started.code
      : null;
  return {
    code,
    step: stepOf({ confirmed, waiting, code, expired: kept === "expired" }),
    until,
    keep: setKept,
    drop: () => setKept("canceled"),
  };
}

function stepOf({
  confirmed,
  waiting,
  code,
  expired,
}: Readonly<{
  confirmed: boolean;
  waiting: boolean;
  code: string | null;
  expired: boolean;
}>): Step {
  if (confirmed) return "confirmed";
  if (waiting) return code === null ? "waiting" : "code";
  return expired ? "expired" : "none";
}

/** Says once that a code asked for here arrived. An account that was already
 *  confirmed when the page opened is no news. */
function useConfirmedToast(step: Step, message: string, toast: Toast) {
  const awaited = useRef(false);
  useEffect(() => {
    if (step === "confirmed" && awaited.current) toast.show(message);
    // An expired code keeps the wait: one sent in time may still be read late.
    if (step !== "expired") {
      awaited.current = step === "code" || step === "waiting";
    }
  }, [step, message, toast]);
}

/** A step takes the focused control with it. Focus goes to the row's next one,
 *  or to the panel's title once confirmed, where the next one is Remove. */
function useRowFocus(step: Step) {
  const row = useRef<HTMLDivElement>(null);
  const left = useRef(false);
  const panelTitle = usePanelTitle();
  useLayoutEffect(() => {
    if (!left.current) return;
    left.current = false;
    if (document.activeElement !== document.body) return;
    const next =
      step === "confirmed"
        ? panelTitle()
        : row.current?.querySelector<HTMLElement>("button");
    next?.focus();
  });
  return {
    row,
    onLeft: () => {
      left.current = true;
    },
  };
}

/** Keyed by step, so it unmounts while focus is still on the leaving control. */
function StepFocus({
  row,
  onLeft,
}: Readonly<{ row: RefObject<HTMLElement | null>; onLeft: () => void }>) {
  useFocusHandoff(row, () => {
    onLeft();
    return null;
  });
  return null;
}

function ChatIdentityRow({
  network,
  label,
  identity,
  toast,
}: Readonly<{
  network: Network;
  label: MessageKey;
  identity: Identity | undefined;
  toast: Toast;
}>) {
  const t = useT();
  const name = t(label);
  const { code, step, until, keep, drop } = useChatCode(identity);
  const start = useStart(keep);
  const remove = useRemove(toast, drop);
  const { row, onLeft } = useRowFocus(step);
  useConfirmedToast(
    step,
    t("account.chatConfirmedToast", { network: name }),
    toast,
  );
  const line = useStepLine(network, name, step, until);
  // A confirmed account needs no code, so a refused one is no longer news.
  const failure = remove.error ?? (step === "confirmed" ? null : start.error);

  const getCode = (verb: "account.chatGetCode" | "account.chatGetNewCode") => (
    <Button
      variant="ghost"
      pending={start.isPending}
      waiting={remove.isPending}
      aria-label={t("table.rowVerb", { verb: t(verb), name })}
      onClick={() => {
        remove.reset();
        start.mutate(network);
      }}
    >
      {t(verb)}
    </Button>
  );
  const takeOff = (
    verb: "account.chatCancel" | "account.chatRemove",
    said: Removal["said"],
  ) => (
    <Button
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
  const cancel = takeOff("account.chatCancel", "account.chatCanceled");
  const actions: Record<Step, ReactNode> = {
    none: getCode("account.chatGetCode"),
    expired: getCode("account.chatGetCode"),
    // Its Cancel stands beside the code, on the line under the text.
    code: undefined,
    waiting: (
      <>
        {getCode("account.chatGetNewCode")}
        {cancel}
      </>
    ),
    confirmed: takeOff("account.chatRemove", "account.chatRemoved"),
  };

  return (
    <div ref={row}>
      <StepFocus key={step} row={row} onLeft={onLeft} />
      <ProviderRow
        mark={<ProviderMark providerKey={network} />}
        name={name}
        status={statusOf(step, t)}
        account={identity?.account_hint}
        facts={line}
        action={actions[step]}
      >
        {code !== null || failure ? (
          <>
            {code !== null && (
              <ChatCode code={code} name={name} cancel={cancel} />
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
function useStepLine(
  network: Network,
  name: string,
  step: Step,
  until: string | undefined,
): string | undefined {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (step === "expired") return t("account.chatExpired");
  if (step === "confirmed" && network === "zalo") {
    return t("account.chatZaloSubmissionHelp");
  }
  if ((step === "code" || step === "waiting") && until !== undefined) {
    return t(step === "code" ? "account.chatCode" : "account.chatWaiting", {
      network: name,
      time: formatTimeOfDay(until, locale, zone),
    });
  }
  return undefined;
}

/** The one-time code, copied rather than typed so a misread letter cannot
 *  spend the ten minutes. */
function ChatCode({
  code,
  name,
  cancel,
}: Readonly<{ code: string; name: string; cancel: ReactNode }>) {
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
      button={{ name: t("table.rowVerb", { verb: copy.label, name }) }}
      action={cancel}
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
                identity={query.data?.find(
                  (identity) => identity.network === entry.network,
                )}
                toast={toast}
              />
            ))}
          </ProviderList>
        </QueryStates>
      </PanelBody>
    </Panel>
  );
}
