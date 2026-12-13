// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import {
  type FormEvent,
  type KeyboardEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react";
import { api } from "../../api/client";
import { TaskTimeField } from "../../components/followuptaskfields";
import { Button, Checkbox, Field, TextInput } from "../../design-system/atoms";
import {
  DateInput,
  type ISODate,
  isoOrBlank,
} from "../../design-system/dateinput";
import { ErrorLine } from "../../design-system/errorline";
import { WriteRefused } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import { calendarDay, dueDayBounds } from "../../format/calendarday";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useLeadDisqualifyReasons } from "../../lib/leaddisqualifyreasons";
import { unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import {
  agreedMoment,
  type CallOutcome,
  type OutcomeEntry,
  type OutcomeItem,
} from "./home.outcome.write";

/** The outcomes that ask for something before they are recorded. */
export type FormKind = Extract<
  CallOutcome,
  | "call_back_later"
  | "meeting_booked"
  | "follow_up_set"
  | "wrong_contact"
  | "not_interested"
>;

export type FormProps = Readonly<{
  kind: FormKind;
  item: OutcomeItem;
  companyId: string | undefined;
  contactId: string | undefined;
  pending: boolean;
  error: unknown;
  onSend: (entry: OutcomeEntry) => void;
  onCancel: () => void;
}>;

type Fields = Readonly<{
  day: string;
  time: string;
  text: string;
  contact: string;
  reason: string;
}>;

type Moment = ReturnType<typeof agreedMoment>;

const TIMED: readonly FormKind[] = ["call_back_later", "meeting_booked"];

// The time input a kind lacks. A callback and a meeting need a clock time. A
// follow-up needs a day, and its clock time is optional.
function timeProblem(
  kind: FormKind,
  time: string,
  moment: Moment,
): MessageKey | undefined {
  const needsDay = kind === "follow_up_set" || TIMED.includes(kind);
  const needsClock = TIMED.includes(kind) && time === "";
  return needsDay && (!moment || needsClock)
    ? "home.outcome.needTime"
    : undefined;
}

// The text or contact input a kind lacks.
function wordsProblem(
  kind: FormKind,
  said: string,
  contact: string,
  leadReason: string | undefined,
): MessageKey | undefined {
  if (kind === "follow_up_set" && said === "") return "home.outcome.needText";
  if (kind === "not_interested" && leadReason === "")
    return "home.outcome.needLeadReason";
  if (kind === "not_interested" && leadReason === undefined && said === "")
    return "home.outcome.needReason";
  if (kind === "wrong_contact" && contact === "")
    return "home.outcome.needContact";
  return undefined;
}

/** The body the inputs make, or the message of the input that is missing. */
function readForm(
  kind: FormKind,
  { day, time, text, contact, reason }: Fields,
  zone: string,
  forLead: boolean,
): { entry: Omit<OutcomeEntry, "item" | "outcome"> } | { problem: MessageKey } {
  const moment = agreedMoment(day, time, zone);
  const said = text.trim();
  const problem =
    timeProblem(kind, time, moment) ??
    wordsProblem(kind, said, contact, forLead ? reason : undefined);
  if (problem) return { problem };
  return {
    entry: {
      ...(kind === "wrong_contact" || kind === "not_interested" ? {} : moment),
      ...(said === "" ? {} : { text: said }),
      ...(kind === "wrong_contact" ? { contact_id: contact } : {}),
      ...(kind === "not_interested" && forLead ? { reason_id: reason } : {}),
    },
  };
}

/** One outcome's inputs. Enter records it, Escape leaves it; nothing is sent to a buyer. */
export function OutcomeForm(props: FormProps) {
  const { kind, item, pending, error, onSend, onCancel } = props;
  const t = useT();
  const zone = useViewerZone();
  const [day, setDay] = useState<ISODate | "">(() =>
    calendarDay(new Date(), zone),
  );
  const [time, setTime] = useState("");
  const [text, setText] = useState("");
  const [contact, setContact] = useState("");
  const [reason, setReason] = useState("");
  const [openDeal, setOpenDeal] = useState(true);
  const [problem, setProblem] = useState<string | undefined>();
  const timed = kind === "call_back_later" || kind === "meeting_booked";
  const dated = timed || kind === "follow_up_set";
  const offersDeal = kind === "meeting_booked" && item.kind === "lead";
  const form = useRef<HTMLFormElement>(null);
  useEffect(() => {
    form.current?.querySelector<HTMLElement>("input")?.focus();
  }, []);
  const leave = (event: KeyboardEvent) => {
    if (event.key !== "Escape") return;
    // The drawer closes on Escape. Here it only leaves the outcome.
    event.stopPropagation();
    onCancel();
  };
  const submit = (event: FormEvent) => {
    event.preventDefault();
    const read = readForm(
      kind,
      { day, time, text, contact, reason },
      zone,
      item.kind === "lead",
    );
    if ("problem" in read) return setProblem(t(read.problem));
    setProblem(undefined);
    onSend({
      item,
      outcome: kind,
      ...read.entry,
      ...(offersDeal ? { open_deal: openDeal } : {}),
    });
  };
  return (
    <form
      ref={form}
      className="home-outcome-form"
      onSubmit={submit}
      onKeyDown={leave}
    >
      {dated && (
        <DayAndTime
          day={day}
          time={time}
          zone={zone}
          onDay={setDay}
          onTime={setTime}
        />
      )}
      {kind === "not_interested" && item.kind === "lead" && (
        <LeadReasonField value={reason} onChange={setReason} />
      )}
      {(kind === "follow_up_set" || kind === "not_interested") && (
        <TextField
          kind={kind}
          forLead={item.kind === "lead"}
          value={text}
          onChange={setText}
        />
      )}
      {offersDeal && (
        <Checkbox
          label={t("home.outcome.openDeal")}
          checked={openDeal}
          onChange={(event) => setOpenDeal(event.target.checked)}
        />
      )}
      {kind === "wrong_contact" && (
        <ContactField {...props} value={contact} onChange={setContact} />
      )}
      <ErrorLine id="home-outcome-problem">{problem}</ErrorLine>
      {error ? (
        <WriteRefused titleKey="home.outcome.failed" error={error} />
      ) : null}
      <div className="home-outcome-actions">
        <Button type="submit" variant="primary" pending={pending}>
          {t("home.outcome.record")}
        </Button>
        <Button variant="ghost" onClick={onCancel} disabled={pending}>
          {t("home.outcome.cancel")}
        </Button>
      </div>
    </form>
  );
}

function TextField({
  kind,
  forLead,
  value,
  onChange,
}: Readonly<{
  kind: FormKind;
  forLead: boolean;
  value: string;
  onChange: (text: string) => void;
}>) {
  const t = useT();
  const label =
    kind === "follow_up_set"
      ? t("home.outcome.agreed")
      : t(forLead ? "lead.disqualify.note" : "home.outcome.reason");
  return (
    <Field label={label} required={!forLead}>
      {(control) => (
        <TextInput
          {...control}
          value={value}
          onChange={(event) => onChange(event.target.value)}
        />
      )}
    </Field>
  );
}

/** The administered reasons a lead may be closed with, the same list the lead page offers. */
function LeadReasonField({
  value,
  onChange,
}: Readonly<{ value: string; onChange: (id: string) => void }>) {
  const t = useT();
  const reasons = useLeadDisqualifyReasons();
  const options = (Array.isArray(reasons.data) ? reasons.data : [])
    .filter((reason) => reason.active)
    .map((reason) => ({ value: reason.id, label: reason.label }));
  return (
    <Field label={t("lead.disqualify.reason")} required>
      {(control) => (
        <Select
          {...control}
          value={value}
          options={options}
          onChange={onChange}
          disabled={reasons.isPending}
        />
      )}
    </Field>
  );
}

function DayAndTime({
  day,
  time,
  zone,
  onDay,
  onTime,
}: Readonly<{
  day: string;
  time: string;
  zone: string;
  onDay: (day: ISODate | "") => void;
  onTime: (time: string) => void;
}>): ReactNode {
  const t = useT();
  return (
    <div className="home-outcome-when">
      <Field label={t("home.outcome.day")}>
        {(control) => (
          <DateInput
            {...control}
            value={isoOrBlank(day)}
            today={calendarDay(new Date(), zone)}
            {...dueDayBounds(zone)}
            onChange={(event) => onDay(event.target.value)}
          />
        )}
      </Field>
      <TaskTimeField
        day={day}
        value={time}
        onChange={onTime}
        label={t("home.outcome.time")}
      />
    </div>
  );
}

/** The company's other contacts, from the account's own contact list. */
function ContactField({
  companyId,
  contactId,
  value,
  onChange,
}: FormProps & Readonly<{ value: string; onChange: (id: string) => void }>) {
  const t = useT();
  const contacts = useQuery({
    queryKey: ["home", "outcome", "contacts", companyId],
    enabled: companyId !== undefined,
    queryFn: async () =>
      unwrap(
        await api.GET("/companies/{id}/contacts", {
          params: { path: { id: companyId ?? "" }, query: { limit: 100 } },
        }),
      ),
  });
  const options = (contacts.data?.data ?? [])
    .filter((contact) => contact.contact_id !== contactId)
    .map((contact) => ({
      value: contact.contact_id,
      label: contact.title
        ? `${contact.full_name}, ${contact.title}`
        : contact.full_name,
    }));
  return (
    <>
      <Field label={t("home.outcome.contact")} required>
        {(control) => (
          <Select
            {...control}
            value={value}
            options={options}
            onChange={onChange}
            disabled={contacts.isPending}
          />
        )}
      </Field>
      {contacts.isSuccess && options.length === 0 && (
        <p className="t-caption">{t("home.outcome.noContacts")}</p>
      )}
    </>
  );
}
