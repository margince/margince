// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { RosterFailedLine } from "../../components/roster";
import { Button, PendingBody } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { Disclosure } from "../../design-system/disclosure";
import { ErrorLine } from "../../design-system/errorline";
import { useT } from "../../i18n";
import { useOAuthApp } from "../../lib/oauth-app";
import type { FlowPlace } from "./connectors.addchannel.address";
import {
  AccountFirstMessage,
  useConnectDialog,
  useFlowAccount,
  useStepTime,
} from "./connectors.addchannel.business";
import { settledAnswer } from "./connectors.addchannel.model";
import { StepActions, type StepNav } from "./connectors.addchannel.parts";
import {
  checkWhatsAppSetup,
  type WhatsAppSetup,
} from "./connectors.businessapi";
import {
  PROVIDER_LINKS,
  StepLinks,
  useVerifyTokenReveal,
  WhatsAppWebhookSteps,
} from "./connectors.businesssetup";
import { WhatsAppSetupFacts } from "./connectors.whatsappsetup";
import {
  SignupNumberPicker,
  WhatsAppSignupButton,
} from "./connectors.whatsappsignup";

/** The first WhatsApp step: Connect with Meta where the installation has the
 *  Meta app, and the way by hand with where in Meta each value is. */
export function WhatsAppConnectChoice({
  onManual,
}: Readonly<{ onManual: () => void }>) {
  const t = useT();
  const metaApp = useOAuthApp("meta");
  const signup = Boolean(metaApp.data?.configured && metaApp.data.config_id);
  // Drawn once the Meta app is read, so the choice does not move under focus.
  if (metaApp.isPending) {
    return <PendingBody label={t("addChannel.whatsapp.loading")} lines={3} />;
  }
  const manual = <WhatsAppManualSteps onEnter={onManual} />;
  return (
    <>
      <p>
        {t(
          signup
            ? "addChannel.whatsapp.metaHelp"
            : "addChannel.whatsapp.metaMissing",
        )}
      </p>
      {signup && (
        <div>
          <WhatsAppSignupButton provider="whatsapp" />
        </div>
      )}
      <p>{t("addChannel.whatsapp.manualHelp")}</p>
      {/* With Connect with Meta on offer, the longer way stays folded. */}
      {signup ? (
        <Disclosure summary={t("addChannel.whatsapp.manualSteps")}>
          {manual}
        </Disclosure>
      ) : (
        manual
      )}
    </>
  );
}

/** Where in Meta each value of the manual connect comes from, in the order
 *  Meta's own guide sets them up. */
function WhatsAppManualSteps({ onEnter }: Readonly<{ onEnter: () => void }>) {
  const t = useT();
  return (
    <Checklist label={t("addChannel.whatsapp.manualSteps")}>
      <ChecklistStep
        state="open"
        title={t("addChannel.whatsapp.appStep")}
        caption={t("addChannel.whatsapp.appStepHelp")}
      >
        <StepLinks
          links={[
            {
              href: PROVIDER_LINKS.metaDashboard,
              label: "connectors.business.metaDashboard",
            },
            {
              href: PROVIDER_LINKS.metaGetStarted,
              label: "addChannel.whatsapp.getStartedGuide",
            },
          ]}
        />
      </ChecklistStep>
      <ChecklistStep
        state="open"
        title={t("addChannel.whatsapp.wabaStep")}
        caption={t("addChannel.whatsapp.wabaStepHelp")}
      />
      <ChecklistStep
        state="open"
        title={t("addChannel.whatsapp.tokenStep")}
        caption={t("addChannel.whatsapp.tokenStepHelp")}
      >
        <StepLinks
          links={[
            {
              href: PROVIDER_LINKS.metaSystemUsers,
              label: "addChannel.whatsapp.systemUsersLink",
            },
            {
              href: PROVIDER_LINKS.metaTokenGuide,
              label: "connectors.business.metaTokenGuide",
            },
          ]}
        />
      </ChecklistStep>
      <ChecklistStep
        state="open"
        title={t("addChannel.whatsapp.secretStep")}
        caption={t("addChannel.whatsapp.secretStepHelp")}
      />
      <ChecklistStep
        state="open"
        title={t("addChannel.whatsapp.enterStep")}
        caption={t("addChannel.whatsapp.enterStepHelp")}
      >
        <div>
          <Button aria-haspopup="dialog" onClick={onEnter}>
            {t("addChannel.whatsapp.manual")}
          </Button>
        </div>
      </ChecklistStep>
    </Checklist>
  );
}

/** Connect with Meta or by hand, the webhook, then a test message. A number
 *  Meta connected skips the webhook: Meta checked it before subscribing. */
export function WhatsAppFlow({
  step,
  place,
  nav,
}: Readonly<{ step: number; place: FlowPlace; nav: StepNav }>) {
  const t = useT();
  const connect = useConnectDialog("whatsapp", (id) => nav.connected(id));
  const { row, gone } = useFlowAccount("whatsapp", place.account, step === 1);
  const created =
    connect.created?.id === place.account ? connect.created : undefined;
  // The account just created stays until a read names it, which may come later.
  const id = gone && !created ? undefined : place.account;
  let body = null;
  if (step === 0 && id) {
    body = <WhatsAppConfirmed id={id} setup={created?.setup} nav={nav} />;
  } else if (step === 0 || !id) {
    body = (
      <>
        {place.signup === "ready" ? (
          <SignupNumberPicker
            teams={connect.teams}
            onConnected={(account) => {
              connect.keep(account);
              nav.connected(account.id, "meta");
            }}
          />
        ) : (
          <>
            <SignupRefusal outcome={place.signup} />
            <WhatsAppConnectChoice onManual={connect.open} />
          </>
        )}
        <RosterFailedLine kind="team" roster={connect.roster} />
        <StepActions
          nav={nav}
          waitFor={t("addChannel.whatsapp.connectFirst")}
        />
      </>
    );
  } else if (step === 1) {
    body = (
      <>
        <WhatsAppWebhook
          id={id}
          webhookUrl={row?.webhookUrl ?? created?.webhookUrl}
          verifyToken={created?.verifyToken}
          verifiedAt={row?.webhookVerifiedAt}
        />
        <StepActions nav={nav} />
      </>
    );
  } else {
    body = (
      <>
        {place.via === "meta" && <SignupConnected number={row?.name} />}
        <AccountFirstMessage
          provider="whatsapp"
          id={id}
          nav={nav}
          send={(name) => t("addChannel.whatsapp.send", { number: name })}
        />
      </>
    );
  }
  return (
    <>
      {body}
      {connect.dialog}
    </>
  );
}

/** Why Meta's login connected nothing, on the step it returned to, so the
 *  admin can start it again or enter the number by hand. */
function SignupRefusal({
  outcome,
}: Readonly<{ outcome: FlowPlace["signup"] }>) {
  const t = useT();
  if (outcome !== "denied" && outcome !== "failed") return null;
  return (
    <ErrorLine inline>
      {t(
        outcome === "denied"
          ? "connectors.whatsapp.signupDenied"
          : "connectors.whatsapp.signupFailed",
      )}
    </ErrorLine>
  );
}

/** A number connected with Meta: its webhook needs nothing from the admin. */
function SignupConnected({ number }: Readonly<{ number?: string }>) {
  const t = useT();
  return (
    <Checklist label={t("addChannel.step.connect")}>
      <ChecklistStep
        state="done"
        title={
          number
            ? t("addChannel.whatsapp.signupDone", { number })
            : t("connectors.whatsapp.signupConnected")
        }
        caption={t("addChannel.whatsapp.signupDoneHelp")}
      />
    </Checklist>
  );
}

/** The values to paste into Meta, then whether Meta's check came back. The
 *  token lives only in the connect's answer; after a reload the admin reveals
 *  it again. */
function WhatsAppWebhook({
  id,
  webhookUrl,
  verifyToken,
  verifiedAt,
}: Readonly<{
  id: string;
  webhookUrl?: string;
  verifyToken?: string;
  verifiedAt?: string | null;
}>) {
  const reveal = useVerifyTokenReveal(id);
  return (
    <>
      <WhatsAppWebhookSteps
        webhookUrl={webhookUrl}
        verifyToken={verifyToken ?? reveal.verifyToken}
        revealToken={reveal.revealToken}
      />
      <WebhookVerified verifiedAt={verifiedAt} />
      {reveal.error && <ErrorLine>{reveal.error}</ErrorLine>}
    </>
  );
}

/** Ticked once Meta checked the Callback URL with this number's token. The
 *  token is the number's own, so any check on record is this setup's. */
export function WebhookVerified({
  verifiedAt,
}: Readonly<{ verifiedAt?: string | null }>) {
  const t = useT();
  const time = useStepTime();
  return (
    <div aria-live="polite">
      <Checklist label={t("addChannel.step.webhook")}>
        {verifiedAt ? (
          <ChecklistStep
            state="done"
            title={t("addChannel.whatsapp.verified", {
              time: time(verifiedAt),
            })}
            caption={t("addChannel.whatsapp.verifiedHelp")}
          />
        ) : (
          <ChecklistStep
            state="waiting"
            waitingLabel={t("addChannel.listening")}
            title={t("addChannel.whatsapp.waitVerify")}
            caption={t("addChannel.whatsapp.waitVerifyHelp")}
          />
        )}
      </Checklist>
    </div>
  );
}

/** What Meta confirmed on connect, and the existing setup check to ask again.
 *  The way on holds while a check runs or after one failed. After a reload
 *  the connect's answer is gone, so the check asks Meta at once. */
function WhatsAppConfirmed({
  id,
  setup,
  nav,
}: Readonly<{ id: string; setup?: WhatsAppSetup; nav: StepNav }>) {
  const t = useT();
  const check = useQuery({
    queryKey: ["whatsapp-setup", id],
    queryFn: () => checkWhatsAppSetup(id),
    initialData: setup,
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const facts = check.data && !check.isError ? check.data : undefined;
  return (
    <>
      {facts && <WhatsAppSetupFacts setup={facts} />}
      <ErrorLine error={!check.isFetching && check.isError && check.error} />
      <div>
        <Button
          pending={check.isFetching}
          onClick={() => {
            void check.refetch();
          }}
        >
          {t("connectors.whatsapp.checkAgain")}
        </Button>
      </div>
      <StepActions
        nav={nav}
        waitFor={settledAnswer(check) ? undefined : t("addChannel.fixFirst")}
      />
    </>
  );
}
