// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { SetupCheckDialog } from "../../components/setupcheck";
import { Button } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { ChoiceList } from "../../design-system/choicelist";
import { ErrorLine } from "../../design-system/errorline";
import { useT } from "../../i18n";
import {
  type BusinessAccount,
  businessAccountsKey,
  checkWhatsAppSetup,
  findWhatsAppNumbers,
  type WhatsAppNumber,
  type WhatsAppSetup,
} from "./connectors.businessapi";

/** Finds the numbers of the account with Meta and lets the admin pick one,
 *  so the phone number id is never typed. */
export function WhatsAppNumberStep({
  wabaId,
  accessToken,
  value,
  onPick,
  ready,
  error,
}: Readonly<{
  wabaId: string;
  accessToken: string;
  value: string;
  onPick: (number: WhatsAppNumber) => void;
  /** Marks a blank account id or token on its field; false stops the lookup. */
  ready: () => boolean;
  error?: string;
}>) {
  const t = useT();
  const find = useMutation({
    mutationFn: (account: { wabaId: string; accessToken: string }) =>
      findWhatsAppNumbers(account.wabaId, account.accessToken),
    gcTime: 0,
  });
  const numbers = find.data ?? [];
  return (
    <div className="form-stack">
      <p>{t("connectors.whatsapp.findHelp")}</p>
      <div>
        <Button
          pending={find.isPending}
          onClick={() => {
            if (ready())
              find.mutate({
                wabaId: wabaId.trim(),
                accessToken: accessToken.trim(),
              });
          }}
        >
          {t("connectors.whatsapp.findNumbers")}
        </Button>
      </div>
      <ErrorLine error={find.isError && find.error} />
      {find.isSuccess && numbers.length === 0 && (
        <p>{t("connectors.whatsapp.noNumbers")}</p>
      )}
      {numbers.length > 0 && (
        <ChoiceList
          legend={t("connectors.whatsapp.pickNumber")}
          value={value}
          onChange={(id) => {
            const picked = numbers.find((number) => number.id === id);
            if (picked) onPick(picked);
          }}
          choices={numbers.map((number) => ({
            value: number.id,
            label: number.displayPhoneNumber,
            description: [number.verifiedName, number.status]
              .filter(Boolean)
              .join(" · "),
          }))}
        />
      )}
      {error && <ErrorLine inline>{error}</ErrorLine>}
    </div>
  );
}

/** What Meta confirmed: the number, the app's subscription to its account,
 *  and the token and app secret pair. Every call of the check carried the
 *  secret's appsecret_proof, which Meta refuses for a token of another app, so
 *  any answer proves the pair. A check that confirms less answers an error. */
function whatsAppSetupFacts(
  setup: WhatsAppSetup,
  t: ReturnType<typeof useT>,
): string[] {
  return [
    t("connectors.whatsapp.numberVerified", {
      number: setup.number.displayPhoneNumber,
    }),
    t(
      setup.subscribedNow
        ? "connectors.whatsapp.subscribedNow"
        : "connectors.whatsapp.subscribedAlready",
    ),
    t("connectors.whatsapp.pairMatched"),
  ];
}

/** Where Meta lists the number. A number on neither platform gets no messages
 *  here, so that step stays open with what the admin does about it. */
function PlatformStep({
  platform,
}: Readonly<{ platform: WhatsAppSetup["platform"] }>) {
  const t = useT();
  switch (platform) {
    case "cloud_api":
    case "coexistence":
      return (
        <ChecklistStep
          state="done"
          title={t(
            platform === "cloud_api"
              ? "connectors.whatsapp.platformCloudApi"
              : "connectors.whatsapp.platformCoexistence",
          )}
        />
      );
    case "neither":
      return (
        <ChecklistStep
          state="open"
          title={t("connectors.whatsapp.platformNeither")}
          caption={t("connectors.whatsapp.platformNeitherHelp")}
        />
      );
    default:
      // An older server sends no platform, and a newer one may name one this
      // client does not know: neither proves the number gets no messages.
      return null;
  }
}

export function WhatsAppSetupFacts({
  setup,
}: Readonly<{ setup: WhatsAppSetup }>) {
  const t = useT();
  return (
    <Checklist label={t("addChannel.whatsapp.checkLabel")}>
      {whatsAppSetupFacts(setup, t).map((fact) => (
        <ChecklistStep key={fact} state="done" title={fact} />
      ))}
      <PlatformStep platform={setup.platform} />
    </Checklist>
  );
}

/** Checks a connected number with Meta again. Meta's verdict on the token
 *  moves the row to or from Replace credentials, so the list is read again
 *  after every check. Repeating it is safe: Meta treats a second subscription
 *  as done. */
export function useWhatsAppCheck() {
  const qc = useQueryClient();
  return async (id: string) => {
    try {
      return await checkWhatsAppSetup(id);
    } finally {
      void qc.invalidateQueries({ queryKey: businessAccountsKey("whatsapp") });
    }
  };
}

export function WhatsAppCheckDialog({
  account,
  onClose,
}: Readonly<{ account: BusinessAccount; onClose: () => void }>) {
  const t = useT();
  const check = useWhatsAppCheck();
  return (
    <SetupCheckDialog
      name={account.name}
      checking={t("connectors.whatsapp.checking")}
      queryKey={["whatsapp-setup", account.id]}
      run={() => check(account.id)}
      facts={(setup) => <WhatsAppSetupFacts setup={setup} />}
      note={<p>{t("connectors.whatsapp.checkWebhook")}</p>}
      onClose={onClose}
    />
  );
}
