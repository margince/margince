// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../../api/schema";
import { TeamPicker } from "../../components/readerteam";
import { ActionRow } from "../../design-system/actionrow";
import { Button } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { type Choice, ChoiceList } from "../../design-system/choicelist";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { DialogCancel } from "../../design-system/dialogcancel";
import { ErrorLine } from "../../design-system/errorline";
import { NewTabMark, OffsiteLink } from "../../design-system/offsitelink";
import { QueryStates } from "../../design-system/querystates";
import { useFieldFaults } from "../../design-system/savepage";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useOAuthApp } from "../../lib/oauth-app";
import {
  blankRequired,
  problemCodeOf,
  problemMessageOf,
} from "../../lib/problem";
import {
  type BusinessProvider,
  businessAccountsKey,
  type CreatedBusinessAccount,
  completeWhatsAppSignup,
  listWhatsAppSignupNumbers,
  startWhatsAppSignup,
  type WhatsAppSignupNumber,
} from "./connectors.businessapi";
import {
  readersDifferMessage,
  seatTeamOf,
} from "./connectors.telegrambusiness.dialogs";

/** How the number reaches Meta: on the Cloud API alone, or staying in the
 *  WhatsApp Business app beside it (Coexistence). */
export type SignupKind = "standard" | "coexistence";
type Team = components["schemas"]["Team"];

/** Whether Connect with Meta can run: the Meta app names its Embedded Signup
 *  configuration. */
export function useWhatsAppSignupReady(): boolean {
  const metaApp = useOAuthApp("meta");
  return Boolean(metaApp.data?.configured && metaApp.data.config_id);
}

/** Connect with Meta, shown for WhatsApp once the Meta app names its
 *  Embedded Signup configuration. */
export function WhatsAppSignupButton({
  provider,
  onLeave,
}: Readonly<{
  provider: BusinessProvider;
  /** Runs as the browser leaves for Meta, to drop what the login replaces. */
  onLeave?: () => void;
}>) {
  const t = useT();
  const ready = useWhatsAppSignupReady();
  const [open, setOpen] = useState(false);
  if (provider !== "whatsapp" || !ready) return null;
  return (
    <>
      <Button aria-haspopup="dialog" onClick={() => setOpen(true)}>
        {t("connectors.whatsapp.signup")}
      </Button>
      {open && (
        <WhatsAppSignupStart onClose={() => setOpen(false)} onLeave={onLeave} />
      )}
    </>
  );
}

/** Asks whether the number stays in the WhatsApp Business app, then sends the
 *  browser to Meta's login, which returns to this page. Nothing is chosen at
 *  first: a Business app number sent the Cloud API way stops working on its
 *  phone, so the admin answers before Continue does anything. */
export function WhatsAppSignupStart({
  onClose,
  onLeave,
  known,
}: Readonly<{
  onClose: () => void;
  onLeave?: () => void;
  /** The kind of a connected number being renewed, when its row shows it. */
  known?: SignupKind;
}>) {
  const t = useT();
  const [kind, setKind] = useState<SignupKind | "">(known ?? "");
  const start = useMutation({
    mutationFn: (chosen: SignupKind) =>
      startWhatsAppSignup(chosen === "coexistence"),
    onSuccess: (address) => {
      onLeave?.();
      globalThis.location.assign(address);
    },
  });
  return (
    <ConfirmModal
      open
      intent="form"
      onClose={onClose}
      title={t("connectors.whatsapp.signupTitle")}
      confirmLabel={t("connectors.whatsapp.signupContinue")}
      pending={start.isPending}
      confirmReason={
        kind === "" ? t("connectors.whatsapp.signupChooseKind") : undefined
      }
      error={start.isError ? problemMessageOf(start.error, t) : null}
      onConfirm={() => {
        if (kind !== "") start.mutate(kind);
      }}
    >
      <div className="form-stack">
        <p>{t("connectors.whatsapp.signupHelp")}</p>
        <ChoiceList
          legend={t("connectors.whatsapp.signupKind")}
          value={kind}
          onChange={setKind}
          choices={[
            {
              value: "standard",
              label: t("connectors.whatsapp.signupStandard"),
              description: t("connectors.whatsapp.signupStandardHelp"),
            },
            {
              value: "coexistence",
              label: t("connectors.whatsapp.signupCoexistence"),
              description: t("connectors.whatsapp.signupCoexistenceHelp"),
            },
          ]}
        />
        {kind !== "" && <SignupKindWarning kind={kind} />}
        <p>
          <OffsiteLink href={SAFE_NUMBER_GUIDE}>
            {t("connectors.whatsapp.signupSafeNumber")}
            <NewTabMark size={14} />
          </OffsiteLink>
        </p>
      </div>
    </ConfirmModal>
  );
}

/** The handbook's answer on which number keeps working where it is today. */
export const SAFE_NUMBER_GUIDE =
  "https://github.com/margince/margince/blob/main/docs/handbook/connecting-whatsapp-and-zalo.md#which-number-should-i-connect-with-meta";

/** What the chosen kind costs the number, said before the admin leaves for
 *  Meta: a Cloud API number leaves WhatsApp on its phone, and a Business app
 *  number files its private chats too. */
function SignupKindWarning({ kind }: Readonly<{ kind: SignupKind }>) {
  const t = useT();
  if (kind === "standard") {
    return (
      <Callout
        tone="warning"
        kind="standing"
        title={t("connectors.whatsapp.signupStandardWarning")}
      />
    );
  }
  return (
    <Callout
      tone="warning"
      kind="standing"
      title={t("connectors.whatsapp.signupCoexistenceWarning")}
    >
      {t("connectors.whatsapp.signupCoexistenceFiled")}
    </Callout>
  );
}

/** After Meta's login returned to the steps: the admin picks one of the
 *  numbers the business gave access to and the team that reads it. The
 *  connect answers the new account, and the steps go on with it. Cancel
 *  leaves the pick; a login that expired offers Connect with Meta again. */
export function SignupNumberPicker({
  teams,
  onConnected,
  onCancel,
}: Readonly<{
  teams: readonly Team[];
  onConnected: (account: CreatedBusinessAccount) => void;
  onCancel: () => void;
}>) {
  const t = useT();
  const qc = useQueryClient();
  const { locale } = useLocale();
  const numbers = useQuery({
    queryKey: ["whatsapp-signup-numbers"],
    queryFn: listWhatsAppSignupNumbers,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const [picked, setPicked] = useState("");
  const [readerTeamId, setReaderTeamId] = useState("");
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const connect = useMutation({
    mutationFn: (choice: {
      picked: string;
      readerTeamId?: string;
      renewsConnectionId?: string;
    }) => {
      const [wabaId = "", phoneNumberId = ""] = choice.picked.split("/");
      return completeWhatsAppSignup({
        wabaId,
        phoneNumberId,
        readerTeamId: choice.readerTeamId,
        renewsConnectionId: choice.renewsConnectionId,
      });
    },
    // The list learns of the number even when the steps moved on meanwhile;
    // only the picker still on screen moves them, through mutate's own callback.
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: businessAccountsKey("whatsapp") });
    },
    onError: (error) => {
      const seated = seatTeamOf(error);
      if (seated) setReaderTeamId(seated);
      // Another admin changed the number meanwhile; the fresh list says
      // whether it renews or needs readers.
      if (problemCodeOf(error) === SELECTION_CHANGED) void numbers.refetch();
    },
  });
  const choices = (numbers.data ?? []).map((entry) => numberChoice(entry, t));
  // A fresh list can refuse the number picked before it; that pick is dropped.
  const pick = choices.some((c) => c.value === picked && !c.disabled)
    ? picked
    : "";
  // A number connected already is renewed in place and keeps its readers.
  const renews = (numbers.data ?? []).find(
    ({ wabaId, number }) => `${wabaId}/${number.id}` === pick,
  )?.connectionId;
  const renewing = renews !== undefined;
  // Every number refused: their lines say why, and nothing is left to connect.
  const nothingToPick = choices.length > 0 && choices.every((c) => c.disabled);
  // An expired login leaves nothing to pick: the form gives way to the restart.
  if ([numbers.error, connect.error].some(isSignupExpired)) {
    return <SignupExpired onRestart={onCancel} />;
  }
  return (
    <div className="form-stack" ref={faultsRoot}>
      <p>{t("connectors.whatsapp.signupPickHelp")}</p>
      <QueryStates
        query={numbers}
        pendingLabel={t("connectors.whatsapp.pickNumber")}
        gone={<SignupExpired onRestart={onCancel} />}
      >
        {numbers.isSuccess && choices.length === 0 && (
          <p>{t("connectors.whatsapp.noNumbers")}</p>
        )}
      </QueryStates>
      {choices.length > 0 && (
        <ChoiceList
          legend={t("connectors.whatsapp.pickNumber")}
          value={pick}
          onChange={(value) => {
            setPicked(value);
            faults.edited("picked");
          }}
          choices={choices}
        />
      )}
      {faults.of("picked") && (
        <ErrorLine inline>{faults.of("picked")}</ErrorLine>
      )}
      {renewing && <p>{t("connectors.whatsapp.signupRenews")}</p>}
      {!renewing && !nothingToPick && (
        <TeamPicker
          teams={teams}
          value={readerTeamId}
          error={faults.of("readerTeamId")}
          onChange={(id) => {
            setReaderTeamId(id);
            faults.edited("readerTeamId");
          }}
        />
      )}
      {connect.isError && (
        <ErrorLine inline>
          {readersDifferMessage(connect.error, teams, t) ??
            problemMessageOf(connect.error, t)}
        </ErrorLine>
      )}
      <ActionRow
        primary={
          !nothingToPick && (
            <Button
              pending={connect.isPending}
              onClick={() => {
                const blank = blankRequired(locale, {
                  picked: [t("connectors.whatsapp.pickNumber"), pick],
                  ...(renewing
                    ? {}
                    : {
                        readerTeamId: [
                          t("sharedMailboxes.readerTeam"),
                          readerTeamId,
                        ],
                      }),
                });
                if (!faults.show(blank)) {
                  connect.mutate(
                    {
                      picked: pick,
                      readerTeamId: renewing ? undefined : readerTeamId,
                      renewsConnectionId: renews,
                    },
                    { onSuccess: onConnected },
                  );
                }
              }}
            >
              {t("connectors.whatsapp.signupConnect")}
            </Button>
          )
        }
      >
        <DialogCancel onClose={onCancel}>{t("create.cancel")}</DialogCancel>
      </ActionRow>
    </div>
  );
}

// A connected number this signup does not renew, and why: its token was pasted
// by hand, or another Meta app's signup holds it. The backend refuses both.
const NOT_RENEWED: Readonly<Record<string, MessageKey>> = {
  entered_by_hand: "connectors.whatsapp.signupEnteredByHand",
  own_app: "connectors.whatsapp.signupOwnApp",
};

/** One number as a pick. A connected number renews in place; one this signup
 *  may not renew stays in the list, refused, with the reason. An older server
 *  sends no `renewal`, and its connected numbers renew as they did. */
function numberChoice(
  { wabaId, number, connectionId, renewal }: WhatsAppSignupNumber,
  t: ReturnType<typeof useT>,
): Choice<string> {
  const refusal = renewal ? NOT_RENEWED[renewal] : undefined;
  const state = connectionId
    ? t(refusal ?? "connectors.whatsapp.signupConnectedNumber")
    : null;
  return {
    value: `${wabaId}/${number.id}`,
    label: number.displayPhoneNumber,
    description: [number.verifiedName, number.status, state]
      .filter(Boolean)
      .join(" · "),
    disabled: connectionId !== undefined && refusal !== undefined,
  };
}

/** The backend's answer once the login it held has expired or was used. */
const SIGNUP_EXPIRED = "whatsapp_signup_expired";
/** The backend's answer when the picked number's connection changed. */
const SELECTION_CHANGED = "whatsapp_selection_changed";

function isSignupExpired(error: unknown): boolean {
  return problemCodeOf(error) === SIGNUP_EXPIRED;
}

/** Why the pick cannot go on, with Meta's login again as the one way on. */
function SignupExpired({ onRestart }: Readonly<{ onRestart: () => void }>) {
  const t = useT();
  return (
    <div className="form-stack">
      <p>{t("connectors.whatsapp.signupExpired")}</p>
      <ActionRow
        primary={
          <WhatsAppSignupButton provider="whatsapp" onLeave={onRestart} />
        }
      >
        <Button onClick={onRestart}>{t("create.cancel")}</Button>
      </ActionRow>
    </div>
  );
}
