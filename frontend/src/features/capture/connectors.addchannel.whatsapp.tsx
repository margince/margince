// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button, PendingBody } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { Disclosure } from "../../design-system/disclosure";
import { useT } from "../../i18n";
import { useOAuthApp } from "../../lib/oauth-app";
import { PROVIDER_LINKS, StepLinks } from "./connectors.businesssetup";
import { WhatsAppSignupButton } from "./connectors.whatsappsignup";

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
