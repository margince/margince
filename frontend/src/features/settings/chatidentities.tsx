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

const REMOVAL_OFFERED: Partial<Record<Step, Removal["said"]>> = {
  code: "account.chatCanceled",
  waiting: "account.chatCanceled",
  confirmed: "account.chatRemoved",
};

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

/** What this tab remembers of a network's code. The code is never put in the
 *  query cache, because the server shows it once. */
type Kept = Readonly<{
  started: Started | null;
  /** The end time the list last gave for a waiting code. */
  listed: string | undefined;
  /** `canceled` holds until the list drops the row, a moment after the cancel. */
  ended: "expired" | "canceled" | null;
}>;

const NOTHING_KEPT: Kept = { started: null, listed: undefined, ended: null };
const EXPIRED: Kept = { ...NOTHING_KEPT, ended: "expired" };

// A row that leaves the list this long before its end time did not expire.
const EXPIRY_MARGIN_MS = 60_000;

const isConfirmed = (row: Identity | undefined) =>
  row?.account_hint !== undefined;

// An unreadable time compares false, so it counts as passed.
const passed = (instant: string, now: number) => !(now < Date.parse(instant));

/** What to keep after the list says `row` at `now`. A late code is filed as a
 *  customer message, so one past its end time is dropped. */
function nextKept(kept: Kept, row: Identity | undefined, now: number): Kept {
  if (isConfirmed(row)) return NOTHING_KEPT;
  const until = row?.expires_at;
  if (kept.ended === "canceled") {
    return until === undefined ? NOTHING_KEPT : kept;
  }
  if (kept.ended === "expired") {
    return until && !passed(until, now) ? NOTHING_KEPT : kept;
  }
  const end = kept.started?.expires_at ?? until ?? kept.listed;
  const takenBack = kept.listed !== undefined && until === undefined;
  const judgedAt = takenBack ? now + EXPIRY_MARGIN_MS : now;
  if (end !== undefined && passed(end, judgedAt)) return EXPIRED;
  if (takenBack) return NOTHING_KEPT;
  return kept.listed === until ? kept : { ...kept, listed: until };
}

function stepOf(kept: Kept, row: Identity | undefined, now: number): Step {
  if (isConfirmed(row)) return "confirmed";
  if (kept.ended !== null) return kept.ended === "expired" ? "expired" : "none";
  const until = row?.expires_at;
  if (until === undefined || passed(until, now)) return "none";
  // Another tab's newer code replaces this one, and has an end time of its own.
  const own = kept.started?.expires_at;
  return own !== undefined && Date.parse(own) === Date.parse(until)
    ? "code"
    : "waiting";
}

/** The step a network is at, and the code this tab asked for while it works. */
function useChatCode(row: Identity | undefined) {
  const [kept, setKept] = useState(NOTHING_KEPT);
  const ticks = row?.expires_at !== undefined || kept.started !== null;
  const now = useNow(ticks ? 1000 : 0);
  const current = nextKept(kept, row, now);
  if (current !== kept) setKept(current);
  const step = stepOf(current, row, now);
  return {
    step,
    code: step === "code" ? (current.started?.code ?? null) : null,
    keep: (started: Started) => setKept({ ...NOTHING_KEPT, started }),
    drop: () => setKept({ ...NOTHING_KEPT, ended: "canceled" }),
  };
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
  toast,
}: Readonly<{
  network: Network;
  label: MessageKey;
  identity: Identity | undefined;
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
  const line = useStepLine(network, name, step, identity?.expires_at);
  const lineId = useId();
  const describedBy = line === undefined ? undefined : lineId;
  // A refusal is news only while the row still offers the verb it refused.
  const removeRefused =
    remove.variables?.said === REMOVAL_OFFERED[step] ? remove.error : null;
  const startRefused = step === "confirmed" ? null : start.error;
  const failure = removeRefused ?? startRefused;

  const getCodeButton = (
    verb: "account.chatGetCode" | "account.chatGetNewCode",
  ) => (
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
                cancel={cancel}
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
  describedBy,
  cancel,
}: Readonly<{
  code: string;
  name: string;
  describedBy: string | undefined;
  cancel: ReactNode;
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
