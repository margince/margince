// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { RosterFailedLine } from "../../components/roster";
import { Button, PendingBody } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { Disclosure } from "../../design-system/disclosure";
import { ErrorLine } from "../../design-system/errorline";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useOAuthApp } from "../../lib/oauth-app";
import type { FlowPlace, SignupOutcome } from "./connectors.addchannel.address";
import {
  useConnectDialog,
  useFlowAccount,
} from "./connectors.addchannel.business";
import { AccountFirstMessage } from "./connectors.addchannel.firstmessage";
import {
  AccountRecheck,
  StepActions,
  type StepNav,
  type WebhookCheckCopy,
  WebhookCheckStep,
} from "./connectors.addchannel.parts";
import type { WhatsAppSetup } from "./connectors.businessapi";
import {
  PROVIDER_LINKS,
  StepLinks,
  useVerifyTokenReveal,
  WhatsAppFieldsStep,
  WhatsAppTestNumberStep,
  WhatsAppWebhookSteps,
} from "./connectors.businesssetup";
import {
  useWhatsAppCheck,
  WhatsAppSetupFacts,
} from "./connectors.whatsappsetup";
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
  const connect = useConnectDialog("whatsapp", nav.connected);
  const { row, created, id } = useFlowAccount("whatsapp", {
    id: place.account,
    listening: step === 1,
    created: connect.created,
    onGone: nav.lost,
  });
  let body = null;
  if (step === 0 && id) {
    body = (
      <WhatsAppConfirmed
        id={id}
        setup={created?.setup}
        auto={place.guide}
        nav={nav}
      />
    );
  } else if (step === 0 || !id) {
    body = (
      <>
        {place.signup === "ready" ? (
          <SignupNumberPicker
            teams={connect.teams}
            onConnected={(account) => connect.keep(account, "meta")}
            onCancel={() => nav.lost("connect")}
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
      <AccountFirstMessage
        key={id}
        provider="whatsapp"
        id={id}
        nav={nav}
        before={place.via === "meta" && <SignupConnected number={row?.name} />}
        send={(name) => t("addChannel.whatsapp.send", { number: name })}
      />
    );
  }
  return (
    <>
      {body}
      {connect.dialog}
    </>
  );
}

/** What each way Meta's return connected nothing says, with the next step. */
const SIGNUP_REFUSALS = {
  expired: "connectors.whatsapp.signupStateExpired",
  other_browser: "connectors.whatsapp.signupOtherBrowser",
  denied: "connectors.whatsapp.signupDenied",
  no_code: "connectors.whatsapp.signupNoCode",
  no_access: "connectors.whatsapp.signupNoAccess",
  read_only_seat: "connectors.whatsapp.signupReadOnlySeat",
  no_app: "connectors.whatsapp.signupNoApp",
  code_refused: "connectors.whatsapp.signupCodeRefused",
  app_refused: "connectors.whatsapp.signupAppRefused",
  meta_unreachable: "connectors.whatsapp.signupMetaUnreachable",
  no_account: "connectors.whatsapp.signupNoAccount",
  failed: "connectors.whatsapp.signupFailed",
} as const satisfies Record<Exclude<SignupOutcome, "ready">, MessageKey>;

/** Why Meta's login connected nothing, on the step it returned to, so the
 *  admin can start it again or enter the number by hand. */
function SignupRefusal({
  outcome,
}: Readonly<{ outcome: FlowPlace["signup"] }>) {
  const t = useT();
  if (!outcome || outcome === "ready") return null;
  return <ErrorLine inline>{t(SIGNUP_REFUSALS[outcome])}</ErrorLine>;
}

/** A number connected with Meta: its webhook needs nothing from the admin. */
function SignupConnected({ number }: Readonly<{ number?: string }>) {
  const t = useT();
  return (
    <ChecklistStep
      state="done"
      title={
        number
          ? t("addChannel.whatsapp.signupDone", { number })
          : t("connectors.whatsapp.signupConnected")
      }
      caption={t("addChannel.whatsapp.signupDoneHelp")}
    />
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
  const t = useT();
  const reveal = useVerifyTokenReveal(id);
  // The token is the number's own, so any check on record is this setup's.
  const check = <WebhookCheckStep at={verifiedAt} copy={WHATSAPP_CHECK} />;
  const steps = (
    <WhatsAppWebhookSteps
      webhookUrl={webhookUrl}
      verifyToken={verifyToken ?? reveal.verifyToken}
      revealToken={reveal.revealToken}
      last={verifiedAt ? undefined : check}
      fields={!verifiedAt}
    />
  );
  return (
    <>
      {/* A number Meta connected, or one checked before, needs nothing pasted. */}
      {verifiedAt ? (
        <>
          <Checklist>
            {check}
            <WhatsAppFieldsStep />
            <WhatsAppTestNumberStep />
          </Checklist>
          <Disclosure summary={t("addChannel.whatsapp.webhookAgain")}>
            {steps}
          </Disclosure>
        </>
      ) : (
        steps
      )}
      {reveal.error && <ErrorLine>{reveal.error}</ErrorLine>}
    </>
  );
}

export const WHATSAPP_CHECK: WebhookCheckCopy = {
  done: "addChannel.whatsapp.verified",
  doneHelp: "addChannel.whatsapp.verifiedHelp",
  waiting: "addChannel.whatsapp.waitVerify",
  waitingHelp: "addChannel.whatsapp.waitVerifyHelp",
};

/** What Meta confirmed on connect, and the existing setup check to ask again.
 *  The way on holds while a check runs or after one failed. The check can
 *  subscribe the app on Meta, so after a reload it waits for the press. */
function WhatsAppConfirmed({
  id,
  setup,
  auto,
  nav,
}: Readonly<{
  id: string;
  setup?: WhatsAppSetup;
  auto?: boolean;
  nav: StepNav;
}>) {
  const check = useWhatsAppCheck();
  return (
    <AccountRecheck
      queryKey={["whatsapp-setup", id]}
      run={() => check(id)}
      proved={setup}
      auto={auto}
      facts={(facts) => <WhatsAppSetupFacts setup={facts} />}
      nav={nav}
    />
  );
}
