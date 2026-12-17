import type { ReactNode } from "react";
import { Callout } from "../../design-system/callout";
import { ProjectPicker, projectLabel } from "../../design-system/projectpicker";
import { Switch } from "../../design-system/switch";
import { listFormat } from "../../format/formatters";
import { useLocale, usePlural, useT } from "../../i18n";
import { useThreadProject } from "../../lib/activityfiling";
import type { Transport } from "../../lib/contacttransports";
import { useProjectRecord } from "../projects/projectrecord";
import { FromMailboxRow } from "./compose.from";
import { StaleThreadNotice } from "./compose.notices";
import { colleagueMailboxesOf } from "./composeanchor";
import type { RecipientCountries } from "./composecountries";
import { RelatedFiling } from "./composedraftcontext";
import type { ComposeFields } from "./composefields";
import type { ComposeRecords } from "./composefiling";
import {
  AddressBlock,
  type AddressLine,
  SubjectRow,
  TransportRow,
} from "./composehead";
import type { RecipientOffers } from "./composerecipients";
import { useReplyRecipient } from "./composereplyrecipient";
import { SavedDraftNotices, type useSavedDraft } from "./composesaveddraft";
import type { MissingField } from "./composesend";
import type { useTransportDial } from "./composetarget";

/**
 * The one control that says which project a message belongs to, beside the
 * subject it tags. A reply and a message started from an account share it.
 */
export function ProjectFiling({
  records,
}: Readonly<{ records: ComposeRecords }>) {
  return (
    <ProjectPicker
      projects={records.reachableProjects}
      projectId={records.projectFiling.projectId}
      onChange={records.projectFiling.setProjectId}
      compact
    />
  );
}

/**
 * Where a CHANNEL reply will be filed, said rather than chosen.
 *
 * A channel send carries the words and the consent purpose and nothing else,
 * since SendMessageRequest has no links and no subject. So the server files the
 * reply under the links of the conversation it answers. A picker here would
 * collect an answer nothing could carry. Mail keeps its choice in the subject
 * tag, and a channel has no subject line to keep it in.
 *
 * It reads the anchor's own project link rather than the picker's list, since
 * that link is what the send inherits. A channel conversation hangs off a
 * contact, whose timeline reaches no project list, and it is filed all the same.
 *
 * Nothing renders while a read is unanswered or when the conversation names no
 * project. An unsettled read is not "no project", and naming a project the send
 * then contradicts is worse than the silence.
 */
function ChannelReplyFiling({ activityId }: Readonly<{ activityId?: string }>) {
  const t = useT();
  const thread = useThreadProject(activityId);
  const { project, settled } = useProjectRecord(thread.projectId);
  if (!thread.settled || !settled || !project) {
    return null;
  }
  return (
    <p>
      {t("compose.channelFiling", {
        // The picker's own label, so a channel reply and a mail reply name
        // the project alike.
        project: projectLabel(project),
      })}
    </p>
  );
}

// The key reaches the client's inbox, so it is a choice the rep sees. On by
// default, because it is what files the client's answer under the project.
export function SubjectTagSwitch({
  filing,
  disabled,
}: Readonly<{
  filing: Pick<ComposeRecords["projectFiling"], "tagged" | "setTagged">;
  disabled: boolean;
}>) {
  const t = useT();
  return (
    <Switch
      label={t("compose.projectKeyInSubject")}
      checked={filing.tagged}
      onChange={filing.setTagged}
      disabled={disabled}
    />
  );
}

// The mail-only half of the head: who the message is to and what it is about.
// A channel request has no room for recipient and subject inputs, so a channel
// reply renders none of this and inherits none of its branching.
function MailOnlyFields({
  to,
  onToChange,
  cc,
  onCcChange,
  bcc,
  onBccChange,
  copiesOpen,
  onOpenCopies,
  recipients,
  onToEditing,
  refused,
  onRefuse,
  addressEpoch,
  subject,
  onSubjectChange,
  rejectionInFlight,
  flagged,
  deadRecipients,
  filing,
  tagging,
  marked,
  countries,
}: Readonly<{
  to: string[];
  onToChange: (next: string[]) => void;
  cc: string[];
  onCcChange: (next: string[]) => void;
  bcc: string[];
  onBccChange: (next: string[]) => void;
  /** Whether the copy rows are drawn. A link until they are asked for. */
  copiesOpen: boolean;
  onOpenCopies: () => void;
  /** The addresses this record already knows, offered as the reader types. */
  recipients: RecipientOffers;
  /** The reader has started typing a recipient, before any is committed. */
  onToEditing: () => void;
  refused: Readonly<Record<AddressLine, readonly string[]>>;
  onRefuse: (line: AddressLine, parts: readonly string[]) => void;
  /** A new number each time the refusals are reset, which empties the boxes. */
  addressEpoch: number;
  subject: string;
  onSubjectChange: (next: string) => void;
  /** The fields a pressed Send is still waiting for. Empty until it is pressed. */
  flagged: ReadonlySet<MissingField>;
  rejectionInFlight: boolean;
  /** The recipients on this draft that are known not to arrive. */
  deadRecipients: readonly string[];
  /** Which project the message files under, beside the subject it tags. */
  filing: ReactNode;
  tagging: ReactNode;
  marked?: Readonly<{ values: ReadonlySet<string>; label: string }>;
  countries?: RecipientCountries;
}>) {
  const t = useT();
  return (
    <>
      <AddressBlock
        key={addressEpoch}
        to={to}
        onToChange={onToChange}
        cc={cc}
        onCcChange={onCcChange}
        bcc={bcc}
        onBccChange={onBccChange}
        copiesOpen={copiesOpen}
        onOpenCopies={onOpenCopies}
        suggestions={recipients}
        onToEditing={onToEditing}
        refused={refused}
        onRefuse={onRefuse}
        invalidTo={flagged.has("to")}
        needTo={t("compose.emptyRecipients")}
        deadRecipients={deadRecipients}
        disabled={rejectionInFlight}
        marked={marked}
        countries={countries}
      />
      <SubjectRow
        subject={subject}
        onChange={onSubjectChange}
        invalid={flagged.has("subject")}
        need={t("compose.missingSubject")}
        disabled={rejectionInFlight}
        aside={filing}
        under={tagging}
      />
    </>
  );
}

// Covering for a colleague is ordinary work, so this states the fact without a
// warning or a live region, and never holds the send.
export function ReplyStandingNotice({
  seats,
  offThread,
  owner,
  nameOf,
}: Readonly<{
  seats: readonly string[];
  offThread: boolean;
  /** The deal owner's name, absent when the roster cannot name the seat. */
  owner: string | undefined;
  nameOf: (linkType: string, linkId: string) => string | undefined;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const ownerLine = owner ? t("compose.dealOwner", { owner }) : undefined;
  const offThreadLine = ownerLine
    ? `${t("compose.notOnThread")} ${ownerLine}`
    : t("compose.notOnThread");
  if (seats.length > 0) {
    return (
      <Callout kind="standing" title={t("compose.colleagueMailboxTitle")}>
        <p>
          {plural("compose.colleagueMailbox", seats.length, {
            names: listFormat(locale, {
              style: "long",
              type: "conjunction",
            }).format(
              seats.map(
                (seat) => nameOf("user", seat) ?? t("compose.colleagueUnnamed"),
              ),
            ),
          })}
        </p>
        {offThread && <p>{offThreadLine}</p>}
      </Callout>
    );
  }
  if (offThread) {
    return (
      <Callout kind="standing" title={t("compose.notOnThreadTitle")}>
        {ownerLine}
      </Callout>
    );
  }
  return null;
}

// Read off the reply recipient the To field is offered from, so the notice and
// the address it explains come from one answer.
function ReplyStanding({
  answering,
  viewerId,
  nameOf,
}: Readonly<{
  answering: string | undefined;
  viewerId: string | undefined;
  nameOf: (linkType: string, linkId: string) => string | undefined;
}>) {
  const standing = useReplyRecipient(answering);
  return (
    <ReplyStandingNotice
      seats={colleagueMailboxesOf(standing.mailboxes, viewerId)}
      offThread={standing.onThread === false}
      owner={standing.dealOwnerId && nameOf("user", standing.dealOwnerId)}
      nameOf={nameOf}
    />
  );
}

// The head the reader scans: how the message goes, whose conversation it is,
// where it files, and the mail-only drafting and address fields.
export function ComposeHead({
  group,
  fields,
  savedDraft,
  dial,
  transports,
  onTransportChange,
  staleThread,
  answering,
  viewerId,
  nameOf,
  activityId,
  records,
  accountCompanyId,
  flagged,
  rejectionInFlight,
  onToEditing,
  marked,
}: Readonly<{
  fields: ComposeFields;
  savedDraft: ReturnType<typeof useSavedDraft>;
  dial: ReturnType<typeof useTransportDial>;
  transports: readonly Transport[];
  onTransportChange: (next: string) => void;
  staleThread: boolean;
  group?: boolean;
  /** The message a mail reply answers. */
  answering: string | undefined;
  viewerId: string | undefined;
  nameOf: (linkType: string, linkId: string) => string | undefined;
  activityId?: string;
  records: ComposeRecords;
  /** The company an account-started message is grounded in, if any. */
  accountCompanyId: string | undefined;
  flagged: ReadonlySet<MissingField>;
  rejectionInFlight: boolean;
  onToEditing: () => void;
  /** Recipients a refused Send named, marked on their chips. */
  marked?: Readonly<{ values: ReadonlySet<string>; label: string }>;
}>) {
  const t = useT();
  const { account } = fields;
  return (
    <>
      <SavedDraftNotices draft={savedDraft} />
      {group && answering && !dial.isChannelReply && (
        <p className="t-caption">{t("compose.checkGroup")}</p>
      )}
      {fields.draftKept && <p role="status">{t("compose.draftKept")}</p>}
      {/* How this goes comes first: a channel carries no subject and names
          no addressee, so the choice governs the fields below it. */}
      <TransportRow
        transports={transports}
        selected={dial.transport}
        onChange={onTransportChange}
      />
      <StaleThreadNotice stale={staleThread} openedOn={dial.transport} />
      <ReplyStanding
        answering={dial.isChannelReply ? undefined : answering}
        viewerId={viewerId}
        nameOf={nameOf}
      />
      {/* Mail chooses where it files in the head. A channel send carries no
          filing field, so it is told what the conversation inherits. */}
      {dial.isChannelReply && <ChannelReplyFiling activityId={activityId} />}
      {!dial.isChannelReply && (
        <FromMailboxRow
          value={fields.from.connectionId}
          onChange={fields.from.setConnectionId}
        />
      )}
      {!dial.isChannelReply && (
        <MailOnlyFields
          marked={marked}
          countries={fields.countries}
          flagged={flagged}
          to={fields.to}
          onToChange={fields.setTo}
          cc={fields.cc}
          onCcChange={fields.setCc}
          bcc={fields.bcc}
          onBccChange={fields.setBcc}
          copiesOpen={fields.copiesOpen}
          onOpenCopies={fields.openCopies}
          recipients={records.recipients}
          onToEditing={onToEditing}
          refused={fields.refusedAddresses}
          onRefuse={fields.refuseAddresses}
          addressEpoch={fields.addressEpoch}
          subject={fields.subject}
          onSubjectChange={fields.setSubject}
          rejectionInFlight={rejectionInFlight}
          deadRecipients={records.deadRecipients}
          filing={
            accountCompanyId === undefined ? (
              <ProjectFiling records={records} />
            ) : (
              <RelatedFiling
                companyId={accountCompanyId}
                projects={records.reachableProjects}
                projectId={records.projectFiling.projectId}
                onProjectChange={records.projectFiling.setProjectId}
                dealId={account.dealId}
                onDealChange={account.setDealId}
              />
            )
          }
          tagging={
            records.projectFiling.ownTag && (
              <SubjectTagSwitch
                filing={records.projectFiling}
                disabled={rejectionInFlight}
              />
            )
          }
        />
      )}
    </>
  );
}
