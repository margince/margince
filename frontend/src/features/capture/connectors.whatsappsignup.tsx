// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery } from "@tanstack/react-query";
import { type ReactNode, useId, useState } from "react";
import type { components } from "../../api/schema";
import { TeamPicker } from "../../components/readerteam";
import { Button, Modal } from "../../design-system/atoms";
import { ChoiceList } from "../../design-system/choicelist";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { QueryStates } from "../../design-system/querystates";
import { useFieldFaults } from "../../design-system/savepage";
import { useLocale, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { useOAuthApp } from "../../lib/oauth-app";
import { blankRequired, problemMessageOf } from "../../lib/problem";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import {
  type BusinessProvider,
  completeWhatsAppSignup,
  listWhatsAppSignupNumbers,
  startWhatsAppSignup,
  type WhatsAppSetup,
} from "./connectors.businessapi";
import {
  readersDifferMessage,
  seatTeamOf,
} from "./connectors.telegrambusiness.dialogs";
import { WhatsAppSetupFacts } from "./connectors.whatsappsetup";

/** The dial Meta's login returns with: ready, denied or failed. */
export const SIGNUP_DIAL = "whatsapp_signup";

type SignupKind = "standard" | "coexistence";
type Team = components["schemas"]["Team"];

/** Connect with Meta, shown for WhatsApp once the Meta app names its
 *  Embedded Signup configuration. */
export function WhatsAppSignupButton({
  provider,
}: Readonly<{ provider: BusinessProvider }>) {
  const t = useT();
  const metaApp = useOAuthApp("meta");
  const [open, setOpen] = useState(false);
  const ready = metaApp.data?.configured && metaApp.data.config_id;
  if (provider !== "whatsapp" || !ready) return null;
  return (
    <>
      <Button aria-haspopup="dialog" onClick={() => setOpen(true)}>
        {t("connectors.whatsapp.signup")}
      </Button>
      {open && <WhatsAppSignupStart onClose={() => setOpen(false)} />}
    </>
  );
}

/** Asks whether the number stays in the WhatsApp Business app, then sends the
 *  browser to Meta's login, which returns to this page. */
function WhatsAppSignupStart({ onClose }: Readonly<{ onClose: () => void }>) {
  const t = useT();
  const [kind, setKind] = useState<SignupKind>("standard");
  const start = useMutation({
    mutationFn: (chosen: SignupKind) =>
      startWhatsAppSignup(chosen === "coexistence"),
    onSuccess: (address) => globalThis.location.assign(address),
  });
  return (
    <ConfirmModal
      open
      intent="form"
      onClose={onClose}
      title={t("connectors.whatsapp.signupTitle")}
      confirmLabel={t("connectors.whatsapp.signupContinue")}
      pending={start.isPending}
      error={start.isError ? problemMessageOf(start.error, t) : null}
      onConfirm={() => start.mutate(kind)}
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
      </div>
    </ConfirmModal>
  );
}

/** After Meta's login returned to this page: the admin picks one of the
 *  numbers the business gave access to and the team that reads it. Renders
 *  nothing when the page was opened plainly. */
export function WhatsAppSignupLanding({
  provider,
  teams,
  onDone,
}: Readonly<{
  provider: BusinessProvider;
  teams: readonly Team[];
  onDone: () => void;
}>) {
  const t = useT();
  const canConnect = useCanWrite("channel_connection", "create");
  const [params] = useUrlParams();
  const landing = params.get(SIGNUP_DIAL);
  if (provider !== "whatsapp" || !canConnect || !landing) return null;
  const close = () => {
    replaceDial(SIGNUP_DIAL, undefined);
    onDone();
  };
  if (landing === "ready")
    return <PickSignupNumber teams={teams} onClose={close} />;
  return (
    <SignupOutcome title={t("connectors.whatsapp.signupTitle")} onClose={close}>
      <ErrorLine inline>
        {t(
          landing === "denied"
            ? "connectors.whatsapp.signupDenied"
            : "connectors.whatsapp.signupFailed",
        )}
      </ErrorLine>
    </SignupOutcome>
  );
}

// Where a signup ended. Nothing is left to confirm or cancel, so Close is the
// one way out.
function SignupOutcome({
  title,
  onClose,
  children,
}: Readonly<{ title: string; onClose: () => void; children: ReactNode }>) {
  const t = useT();
  const titleId = useId();
  return (
    <Modal open onClose={onClose} labelledBy={titleId} intent="form">
      <Heading size="large" className="t-h2 modal-title" id={titleId}>
        {title}
      </Heading>
      <div className="form-stack">{children}</div>
      <div className="actions">
        <Button variant="primary" onClick={onClose}>
          {t("common.close")}
        </Button>
      </div>
    </Modal>
  );
}

function PickSignupNumber({
  teams,
  onClose,
}: Readonly<{ teams: readonly Team[]; onClose: () => void }>) {
  const t = useT();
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
  const [done, setDone] = useState<WhatsAppSetup | null>(null);
  const connect = useMutation({
    mutationFn: (choice: { picked: string; readerTeamId: string }) => {
      const [wabaId = "", phoneNumberId = ""] = choice.picked.split("/");
      return completeWhatsAppSignup({
        wabaId,
        phoneNumberId,
        readerTeamId: choice.readerTeamId,
      });
    },
    onSuccess: (setup) => setDone(setup ?? null),
    onError: (error) => {
      const seated = seatTeamOf(error);
      if (seated) setReaderTeamId(seated);
    },
  });
  if (done)
    return (
      <SignupOutcome
        title={t("connectors.whatsapp.signupConnected")}
        onClose={onClose}
      >
        <WhatsAppSetupFacts setup={done} />
      </SignupOutcome>
    );
  const choices = (numbers.data ?? []).map(({ wabaId, number }) => ({
    value: `${wabaId}/${number.id}`,
    label: number.displayPhoneNumber,
    description: [number.verifiedName, number.status]
      .filter(Boolean)
      .join(" · "),
  }));
  return (
    <ConfirmModal
      open
      intent="form"
      onClose={onClose}
      title={t("connectors.whatsapp.signupPickTitle")}
      confirmLabel={t("connectors.whatsapp.signupConnect")}
      bodyRef={faultsRoot}
      pending={connect.isPending}
      error={
        connect.isError
          ? (readersDifferMessage(connect.error, teams, t) ??
            problemMessageOf(connect.error, t))
          : null
      }
      onConfirm={() => {
        const blank = blankRequired(locale, {
          picked: [t("connectors.whatsapp.pickNumber"), picked],
          readerTeamId: [t("sharedMailboxes.readerTeam"), readerTeamId],
        });
        if (!faults.show(blank)) connect.mutate({ picked, readerTeamId });
      }}
    >
      <div className="form-stack">
        <p>{t("connectors.whatsapp.signupPickHelp")}</p>
        <QueryStates
          query={numbers}
          pendingLabel={t("connectors.whatsapp.pickNumber")}
        >
          {numbers.isSuccess && choices.length === 0 && (
            <p>{t("connectors.whatsapp.noNumbers")}</p>
          )}
        </QueryStates>
        {choices.length > 0 && (
          <ChoiceList
            legend={t("connectors.whatsapp.pickNumber")}
            value={picked}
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
        <TeamPicker
          teams={teams}
          value={readerTeamId}
          error={faults.of("readerTeamId")}
          onChange={(id) => {
            setReaderTeamId(id);
            faults.edited("readerTeamId");
          }}
        />
      </div>
    </ConfirmModal>
  );
}
