import { useMutation, useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ContactStops } from "../../components/stops";
import { Badge, Button, Modal, Skeleton } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { Ban, Check, Download, Mail } from "../../design-system/icons";
import { Panel, PanelBody } from "../../design-system/panel";
import { useLocale, useT } from "../../i18n";
import { useCanWriteRecord } from "../../lib/capability";
import { downloadBytes } from "../../lib/download";
import { problemMessageOf, throwProblem, unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { ConfirmDetailsAction } from "./confirmdetailsaction";
import { ConsentSection } from "./consent";
import { consentPurposeName, consentReason } from "./consentreason";
import { scopedConsentWord } from "./contactreadings";
import { KnownPersonallyAction } from "./knownpersonally";
import {
  RetractAcquisitionRequest,
  RetractRecordedRequest,
} from "./retractrequest";
import { StandingExceptions } from "./standingexceptions";
import "../../components/railrow.css";
import "./contact360.css";

type Contact360 = components["schemas"]["Contact360"];
type ContactConsentGuard = components["schemas"]["ContactConsentGuard"];
type GuardEntry = components["schemas"]["ContactConsentGuardEntry"];

/** The guard's verdict per purpose, read once per contact: the left column
 *  and the Research tab's consent panel share the cached answer. The server
 *  refuses it for an archived row, so `enabled` waits for the row. */
export function useConsentGuard(contactId: string, enabled: boolean) {
  return useQuery({
    queryKey: ["contactConsentGuard", contactId],
    enabled,
    queryFn: async (): Promise<ContactConsentGuard> =>
      unwrap(
        await api.GET("/contacts/{id}/consent/guard", {
          params: { path: { id: contactId } },
        }),
      ),
  });
}

/** The guard's answer as the left column reads it. */
export type ConsentRead = Readonly<{
  guard: ContactConsentGuard | undefined;
  loading: boolean;
  failed: boolean;
  onRetry?: () => void;
}>;

// Correspondence is the one purpose the mail row speaks for. A reply rides
// it, and it is the only one an inbound message can flip on its own.
function correspondenceOf(entries: readonly GuardEntry[]) {
  return entries.find(
    (entry) => entry.purpose_class === "business_correspondence",
  );
}

/**
 * The mark the left column puts on the primary address when the correspondence
 * verdict is a problem: nothing recorded, or a stop. A permission draws none,
 * and so does a guard still loading.
 */
export function ConsentMark({ consent }: Readonly<{ consent: ConsentRead }>) {
  const t = useT();
  // A failed read must not look like the silence an allowed verdict leaves.
  if (consent.failed) {
    return (
      <ErrorLine
        inline
        actions={
          consent.onRetry && (
            <Button variant="link" onClick={consent.onRetry}>
              {t("common.retry")}
            </Button>
          )
        }
      >
        {t("consent.guardFailed")}
      </ErrorLine>
    );
  }
  if (consent.loading || !consent.guard) {
    return null;
  }
  const entry = correspondenceOf(consent.guard.entries ?? []);
  if (entry?.verdict === "allowed") {
    return null;
  }
  if (entry?.verdict === "blocked") {
    return <VerdictWord entry={entry} />;
  }
  return (
    <Badge job="status" tone="warning">
      {t("consent.reason.no_consent")}
    </Badge>
  );
}

// The verdict colours the badge and scopedConsentWord words it. A verdict off
// a newer server is a gap and stays grey text.
const VERDICT_BADGE = {
  allowed: { tone: "success", icon: Check },
  blocked: { tone: "warning", icon: Ban },
} as const;

function VerdictWord({ entry }: Readonly<{ entry: GuardEntry | undefined }>) {
  const t = useT();
  const verdict = entry?.verdict;
  const word = entry
    ? scopedConsentWord(entry, t)
    : t("contact.consent.fact.nothingRecorded");
  const badge =
    verdict === "allowed" || verdict === "blocked"
      ? VERDICT_BADGE[verdict]
      : undefined;
  if (!badge) {
    return <span className="pe-detail-unknown">{word}</span>;
  }
  return (
    <Badge job="status" tone={badge.tone} icon={badge.icon}>
      {word}
    </Badge>
  );
}

/**
 * The Research tab's consent panel. It lists every purpose other than
 * correspondence by name, each with the reason it answers as it does. Then
 * come the recorded consent and proof behind them, and the request that asks
 * the contact to confirm their details. A rep refused at the composer finds here which
 * purpose refused them, and why.
 */
export function ContactConsentPanel({ view }: Readonly<{ view: Contact360 }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const guard = useConsentGuard(view.contact.id, !view.contact.archived_at);
  const manage = useManageConsent(view);
  const mayWrite = useCanWriteRecord("contact", view.contact);
  const entries = guard.data?.entries ?? [];
  const correspondence = correspondenceOf(entries);
  const emails = view.contact.emails ?? [];
  const hasEmail = emails.length > 0;
  const knownRecipient =
    emails.length === 1 || emails.some((email) => email.is_primary);
  const purposes = entries.filter(
    (entry) => entry.channel === "email" && entry !== correspondence,
  );
  return (
    <Panel title={t("contact.rail.consentTitle")}>
      <PanelBody>
        {guard.isPending && <Skeleton width="100%" />}
        {hasEmail &&
          [correspondence, ...purposes]
            .filter((entry): entry is GuardEntry => entry !== undefined)
            .map((entry) => (
              <div key={entry.purpose_key}>
                <div className="pe-rail-row">
                  <span className="pe-rail-label">
                    <Mail size={15} aria-hidden="true" />
                    {consentPurposeName(entry, t)}
                  </span>
                  <VerdictWord entry={entry} />
                </div>
                {entry.reason && (
                  <p className="pe-colleague-proof t-caption">
                    {consentReason(entry, t, locale, zone)}
                  </p>
                )}
                <RetractRecordedRequest
                  contactId={view.contact.id}
                  event={entry.qualifying_event}
                  mayWrite={mayWrite}
                />
                {entry === correspondence && (
                  <KnownPersonallyAction
                    contactId={view.contact.id}
                    event={entry.qualifying_event}
                    mayWrite={mayWrite}
                  />
                )}
              </div>
            ))}
        <RetractAcquisitionRequest
          contactId={view.contact.id}
          request={view.contact.acquisition_request}
          mayWrite={mayWrite}
        />
        <ContactStops contactId={view.contact.id} />
        <StandingExceptions key={view.contact.id} contactId={view.contact.id} />
        <OptOutRecordsDownload contactId={view.contact.id} />
        <p className="panel-intro">{t("consent.permissionScope")}</p>
        <Button variant="ghost" onClick={manage.open}>
          {t("consent.manage")}
        </Button>
      </PanelBody>
      <ConfirmDetailsAction
        key={view.contact.id}
        contactId={view.contact.id}
        mayWrite={mayWrite}
        recipient={knownRecipient ? view.contact.primary_email : undefined}
        unavailableReason={
          !hasEmail ? t("contact.rail.noEmailAddress") : undefined
        }
      />
      {manage.element}
    </Panel>
  );
}

/** The drawer behind "Manage consent", opened from the consent panel and from
 *  the left column's Consent section. */
export function useManageConsent(view: Contact360) {
  const t = useT();
  const titleId = useId();
  const [open, setOpen] = useState(false);
  // Opened once, mounted from then on. The section reads consent and the
  // purpose catalogue, and a reader would watch an emptied drawer leave on
  // close.
  const [everOpened, setEverOpened] = useState(false);
  return {
    open: () => {
      setEverOpened(true);
      setOpen(true);
    },
    element: (
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent="drawer"
      >
        <div className="pe-drawer-title">
          <Heading size="large" id={titleId}>
            {t("consent.manage")}
          </Heading>
        </div>
        {everOpened && (
          <ConsentSection
            contactId={view.contact.id}
            contact={view.contact}
            showConfirm={false}
            titleLevel={3}
          />
        )}
      </Modal>
    ),
  };
}

/** The contact's registrations, refusals and opt-out receipts as one file, the
 *  records an inspector may ask to see. The server decides who may read them. */
function OptOutRecordsDownload({ contactId }: Readonly<{ contactId: string }>) {
  const t = useT();
  const download = useMutation({
    mutationFn: async (id: string) => {
      const { data, error } = await api.GET(
        "/contacts/{id}/consent/optout-records",
        { params: { path: { id } } },
      );
      if (error) throwProblem(error);
      return data;
    },
    onSuccess: (records, id) =>
      downloadBytes(
        JSON.stringify(records, null, 2),
        `optout-records-${id}.json`,
        "application/json",
      ),
  });
  return (
    <div>
      <Button
        variant="ghost"
        pending={download.isPending}
        onClick={() => download.mutate(contactId)}
      >
        <Download aria-hidden />
        {t("consent.optOutRecords")}
      </Button>
      {download.isError && (
        <ErrorLine>{problemMessageOf(download.error, t)}</ErrorLine>
      )}
    </div>
  );
}
