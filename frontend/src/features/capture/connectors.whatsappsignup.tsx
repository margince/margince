// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../../api/schema";
import { TeamPicker } from "../../components/readerteam";
import { ChoiceList } from "../../design-system/choicelist";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { QueryStates } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { problemMessageOf } from "../../lib/problem";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import {
  completeWhatsAppSignup,
  listWhatsAppSignupNumbers,
  startWhatsAppSignup,
  type WhatsAppSetup,
} from "./connectors.businessapi";
import { WhatsAppSetupFacts } from "./connectors.whatsappsetup";

/** The dial Meta's login returns with: ready, denied or failed. */
export const SIGNUP_DIAL = "whatsapp_signup";

type SignupKind = "standard" | "coexistence";

/** Asks whether the number stays in the WhatsApp Business app, then sends the
 *  browser to Meta's login, which returns to this page. */
export function WhatsAppSignupStart({
  onClose,
}: Readonly<{ onClose: () => void }>) {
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

/** Where Meta's login returned to, or null when the page was opened plainly. */
export function useSignupLanding(): string | null {
  const [params] = useUrlParams();
  return params.get(SIGNUP_DIAL) ?? null;
}

/** After Meta's login: the admin picks one of the numbers the business gave
 *  access to and the team that reads it. */
export function WhatsAppSignupFinish({
  landing,
  teams,
  onDone,
}: Readonly<{
  landing: string;
  teams: readonly components["schemas"]["Team"][];
  onDone: () => void;
}>) {
  const t = useT();
  const close = () => {
    replaceDial(SIGNUP_DIAL, undefined);
    onDone();
  };
  if (landing !== "ready")
    return (
      <ConfirmModal
        open
        intent="form"
        onClose={close}
        title={t("connectors.whatsapp.signupTitle")}
        confirmLabel={t("common.close")}
        onConfirm={close}
      >
        <ErrorLine inline>
          {t(
            landing === "denied"
              ? "connectors.whatsapp.signupDenied"
              : "connectors.whatsapp.signupFailed",
          )}
        </ErrorLine>
      </ConfirmModal>
    );
  return <PickSignupNumber teams={teams} onClose={close} />;
}

function PickSignupNumber({
  teams,
  onClose,
}: Readonly<{
  teams: readonly components["schemas"]["Team"][];
  onClose: () => void;
}>) {
  const t = useT();
  const numbers = useQuery({
    queryKey: ["whatsapp-signup-numbers"],
    queryFn: listWhatsAppSignupNumbers,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const [picked, setPicked] = useState("");
  const [readerTeamId, setReaderTeamId] = useState("");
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
  });
  if (done)
    return (
      <ConfirmModal
        open
        intent="form"
        onClose={onClose}
        title={t("connectors.whatsapp.signupConnected")}
        confirmLabel={t("common.close")}
        onConfirm={onClose}
      >
        <WhatsAppSetupFacts setup={done} />
      </ConfirmModal>
    );
  return (
    <ConfirmModal
      open
      intent="form"
      onClose={onClose}
      title={t("connectors.whatsapp.signupPickTitle")}
      confirmLabel={t("connectors.whatsapp.signupConnect")}
      confirmDisabled={picked === "" || readerTeamId === ""}
      pending={connect.isPending}
      error={connect.isError ? problemMessageOf(connect.error, t) : null}
      onConfirm={() => connect.mutate({ picked, readerTeamId })}
    >
      <div className="form-stack">
        <p>{t("connectors.whatsapp.signupPickHelp")}</p>
        <QueryStates
          query={numbers}
          pendingLabel={t("connectors.whatsapp.pickNumber")}
        >
          {numbers.data?.length === 0 && (
            <p>{t("connectors.whatsapp.noNumbers")}</p>
          )}
          {(numbers.data?.length ?? 0) > 0 && (
            <ChoiceList
              legend={t("connectors.whatsapp.pickNumber")}
              value={picked}
              onChange={setPicked}
              choices={(numbers.data ?? []).map(({ wabaId, number }) => ({
                value: `${wabaId}/${number.id}`,
                label: number.displayPhoneNumber,
                description: [number.verifiedName, number.status]
                  .filter(Boolean)
                  .join(" · "),
              }))}
            />
          )}
        </QueryStates>
        <TeamPicker
          teams={teams}
          value={readerTeamId}
          onChange={setReaderTeamId}
        />
      </div>
    </ConfirmModal>
  );
}
