import { useMutation, useQuery } from "@tanstack/react-query";
import { Ban, Check, Download, Mail } from "lucide-react";
import { useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ContactStops } from "../../components/stops";
import { Badge, Button, Modal, Skeleton } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { Panel, PanelBody } from "../../design-system/panel";
import type { DetailRow } from "../../design-system/recorddetails";
import { type Translator, useLocale, useT } from "../../i18n";
import { useCanWriteRecord } from "../../lib/capability";
import { useProviderLabel } from "../../lib/channelproviders";
import { downloadBytes } from "../../lib/download";
import { problemMessageOf, throwProblem, unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { ConfirmDetailsAction, ConsentSection } from "../privacy/consent";
import { consentPurposeName, consentReason } from "./consentreason";
import { scopedConsentWord } from "./contactreadings";
import {
  RetractAcquisitionRequest,
  RetractRecordedRequest,
} from "./retractrequest";
import { StandingExceptions } from "./standingexceptions";

type Contact360 = components["schemas"]["Contact360"];
type ContactConsentGuard = components["schemas"]["ContactConsentGuard"];
type GuardEntry = components["schemas"]["ContactConsentGuardEntry"];
type Channel = GuardEntry["channel"];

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
  onRetry: () => void;
}>;

// Correspondence is the one purpose the mail row speaks for. A reply rides
// it, and it is the only one an inbound message can flip on its own.
function correspondenceOf(entries: readonly GuardEntry[]) {
  return entries.find(
    (entry) => entry.purpose_class === "business_correspondence",
  );
}

/**
 * The left column's "Consent & channels" rows: one per transport the guard
 * answers on, then each chat identity the contact holds. Reachability is a
 * fact about the record and the verdict a fact about consent. A row says the
 * first before the second. Permission to send with nowhere to send is not one
 * a rep can act on.
 */
export function useConsentRows(
  view: Contact360,
  consent: ConsentRead,
): DetailRow[] {
  const t = useT();
  const providerLabel = useProviderLabel();
  const entries = consent.guard?.entries ?? [];
  const correspondence = correspondenceOf(entries);
  if (consent.loading) {
    return [
      { key: "consent-loading", term: <Skeleton width="4rem" />, value: null },
    ];
  }
  if (consent.failed) {
    return [
      {
        key: "consent-failed",
        term: t("contact.rail.consentTitle"),
        value: (
          <span role="alert">
            {t("consent.guardFailed")}{" "}
            <Button variant="link" onClick={consent.onRetry}>
              {t("common.retry")}
            </Button>
          </span>
        ),
        block: true,
      },
    ];
  }
  const transports = Object.entries(TRANSPORT_ROWS).map(([channel, row]) => ({
    key: channel,
    transport: true,
    ...row({ contact: view.contact, entries, correspondence, t }),
  }));
  // A blocked identity keeps its row with `reachable: false`: the conversation
  // happened, and hiding its transport would pretend they were never here.
  const chats = (view.contact.reachability ?? []).map((channel) => ({
    key: `chat-${channel.provider}`,
    transport: false,
    label: providerLabel(channel.provider),
    reachable: channel.reachable,
    entry: correspondence,
    unreachableWord: t("contact.rail.channelNotDeliverable"),
  }));
  // A transport with no address to send to has no verdict a rep can act on.
  return [...transports, ...chats].map((row) => ({
    key: row.key,
    term: row.label,
    empty: row.transport && !row.reachable,
    value: row.reachable ? (
      <VerdictWord entry={row.entry} />
    ) : (
      <span className="pe-detail-unknown">{row.unreachableWord}</span>
    ),
  }));
}

type TransportReading = Readonly<{
  contact: Contact360["contact"];
  entries: readonly GuardEntry[];
  correspondence: GuardEntry | undefined;
  t: Translator;
}>;

type TransportRow = Readonly<{
  label: string;
  reachable: boolean;
  entry: GuardEntry | undefined;
  unreachableWord: string;
}>;

// One row per channel the guard answers on, keyed by the contract's union.
// A channel it gains or drops fails the build here, so no entry reaches the
// column with nowhere to be drawn.
const TRANSPORT_ROWS: Record<
  Channel,
  (reading: TransportReading) => TransportRow
> = {
  email: ({ contact, correspondence, t }) => ({
    label: t("contact.consent.businessMail"),
    reachable: (contact.emails?.length ?? 0) > 0,
    entry: correspondence,
    unreachableWord: t("contact.rail.noEmailAddress"),
  }),
  phone: ({ contact, entries, t }) => ({
    label: t("contact.rail.phone"),
    reachable: (contact.phones?.length ?? 0) > 0,
    entry: entries.find((entry) => entry.channel === "phone"),
    unreachableWord: t("contact.rail.noPhoneNumber"),
  }),
};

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
    <Badge tone={badge.tone} icon={badge.icon}>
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
