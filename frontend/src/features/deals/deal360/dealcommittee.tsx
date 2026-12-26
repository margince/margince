// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The buying committee as one list, our team and then their team. A row is a
// face, a name and one line of facts. A seat Margince added carries its mark.
// A row's verbs show while the row is hovered or holds focus.

import { type ReactNode, useId } from "react";
import type { components } from "../../../api/schema";
import { Avatar } from "../../../design-system/avatar";
import { Heading } from "../../../design-system/heading";
import { Plus } from "../../../design-system/icons";
import { SparksGlyph } from "../../../design-system/sparksmark";
import {
  SurfaceState,
  sectionState,
} from "../../../design-system/surfacestate";
import { useDetailTooltip } from "../../../design-system/tooltip";
import { formatNumber } from "../../../format/format";
import { type Locale, type Translator, useT } from "../../../i18n";
import { navigate } from "../../../lib/router";
import type { CommitteeColleague } from "./dealcommitteeteam";
import {
  type CommitteeGapRow,
  type CommitteeSeatRow,
  committeeRows,
  type SeatWroteOn,
} from "./dealoverviewrows";
import { committeeOf } from "./dealstanding";
import "./dealcommittee.css";

type DealCoverage = components["schemas"]["DealCoverage"];
type DealCoverageRisk = components["schemas"]["DealCoverageRisk"];

/** isGapRisk says whether a coverage finding means a seat is missing. */
export function isGapRisk(risk: DealCoverageRisk): boolean {
  return risk.kind === "coverage_gap" || risk.kind === "single_threaded_theirs";
}

/** ghostCount reports how many seats the coverage rules say are missing. */
export function ghostCount(risks: readonly DealCoverageRisk[]): number {
  return risks.filter(isGapRisk).length;
}

type DealCoverageSeat = components["schemas"]["DealCoverageSeat"];

/** A contact on the buying side with every role their seats hold. */
export type CommitteeContact = Omit<DealCoverageSeat, "role"> &
  Readonly<{ roles: string[] }>;

/**
 * committeeContacts folds the seats into one entry per contact. A contact may
 * hold several roles on one deal, and is still one contact on the committee.
 */
export function committeeContacts(
  seats: readonly DealCoverageSeat[],
): CommitteeContact[] {
  const contacts = new Map<string, CommitteeContact>();
  for (const { role, ...seat } of seats) {
    const held = contacts.get(seat.contact_id);
    if (held) {
      held.roles.push(role);
    } else {
      contacts.set(seat.contact_id, { ...seat, roles: [role] });
    }
  }
  return [...contacts.values()];
}

/** What the card knows of one seat beyond the coverage read. */
export type SeatExtras = Readonly<{
  // Margince seated this contact itself, from what the deal's records name.
  added: boolean;
  // The seat's Edit and Remove, for a reader who may change it.
  verbs?: ReactNode;
}>;

/** Seats a stakeholder for one gap; `describedBy` names the gap's words. */
export type AddSeat = (
  gap?: CommitteeGapRow,
  describedBy?: string,
) => ReactNode;

/**
 * CommitteeReading draws our team, then their team, as one list. `addSeat` is
 * absent for a reader who may not add a stakeholder; `seatExtras` and
 * `colleagueVerbs` say what the card knows beyond the coverage read.
 */
export function CommitteeReading({
  coverage,
  withheld,
  pending,
  team,
  teamPending,
  teamUnread,
  roleLabel,
  wroteOn,
  addSeat,
  seatExtras,
  colleagueVerbs,
  addColleague,
}: Readonly<{
  coverage?: DealCoverage;
  withheld: boolean;
  pending: boolean;
  team: readonly CommitteeColleague[];
  // The read of who works the deal is out, or failed, so the list may be short.
  teamPending?: boolean;
  teamUnread?: boolean;
  roleLabel: (role: string) => string;
  wroteOn?: SeatWroteOn;
  addSeat?: AddSeat;
  seatExtras?: (contactId: string, name: string) => SeatExtras;
  // The verb that names a colleague on the deal; absent for a reader who may
  // not.
  addColleague?: ReactNode;
  colleagueVerbs?: (colleague: CommitteeColleague) => ReactNode;
}>) {
  const t = useT();
  const oursId = useId();
  const theirsId = useId();
  const { seats, gaps } = committeeRows(coverage, t, roleLabel, wroteOn);
  const state = sectionState(
    // Undefined while pending: it is the only input sectionState reads as
    // "loading" rather than "unavailable".
    pending
      ? undefined
      : withheld
        ? { sections_omitted: ["stakeholders"] }
        : { sections_omitted: [] },
    "stakeholders",
    Boolean(coverage),
    seats.length + gaps.length,
    pending,
  );
  return (
    <div className="dc-committee">
      <section className="dc-side" aria-labelledby={oursId}>
        <Heading size="xxsmall" as="h3" className="dc-side-title" id={oursId}>
          {t("deal.committee.ourTeam")}
        </Heading>
        <ul className="dc-rows">
          {team.map((colleague) => (
            <li key={colleague.key} className="dc-row">
              <span className="dc-seat">
                <Face name={colleague.name} identity={colleague.key} />
                <span className="dc-row-text">
                  <ColleagueName
                    name={colleague.name}
                    added={colleague.added}
                  />
                  {(colleague.jobs || colleague.carries) && (
                    <span className="dc-row-sub">
                      {colleague.jobs}
                      {colleague.jobs && colleague.carries && " · "}
                      {colleague.carries && (
                        <span className="dc-row-warn">
                          {t("deal.committee.carriesContact")}
                        </span>
                      )}
                    </span>
                  )}
                </span>
              </span>
              <RowVerbs>{colleagueVerbs?.(colleague)}</RowVerbs>
            </li>
          ))}
          {addColleague && <AddRow>{addColleague}</AddRow>}
        </ul>
        {teamUnread && (
          <p className="t-caption">{t("deal.committee.teamUnread")}</p>
        )}
        {!teamUnread && !teamPending && team.length === 0 && (
          <p className="t-caption">{t("assignments.empty")}</p>
        )}
      </section>
      <section className="dc-side" aria-labelledby={theirsId}>
        <Heading size="xxsmall" as="h3" className="dc-side-title" id={theirsId}>
          {t("deal.committee.theirTeam")}
        </Heading>
        <SurfaceState
          loadingLabel={t("deal.committee.title")}
          state={state}
          emptyLabel={t("deal.standing.committee.none")}
        >
          <ul className="dc-rows">
            {seats.map((seat) => (
              <ContactRow key={seat.key} seat={seat} seatExtras={seatExtras} />
            ))}
            {gaps.map((gap) => (
              <GapRow key={gap.key} gap={gap} addSeat={addSeat} />
            ))}
            {addSeat && gaps.length === 0 && <AddRow>{addSeat()}</AddRow>}
          </ul>
        </SurfaceState>
        {state === "empty" && addSeat && (
          <ul className="dc-rows">
            <AddRow>{addSeat()}</AddRow>
          </ul>
        )}
      </section>
    </div>
  );
}

function GapRow({
  gap,
  addSeat,
}: Readonly<{ gap: CommitteeGapRow; addSeat?: AddSeat }>) {
  const titleId = useId();
  return (
    <li className="dc-row dc-row-gap">
      <span className="dc-seat">
        <span className="dc-face dc-face-open" aria-hidden="true">
          <Plus />
        </span>
        <span className="dc-row-text">
          <span className="dc-row-name" id={titleId}>
            {gap.title}
          </span>
          {addSeat?.(gap, titleId)}
        </span>
      </span>
    </li>
  );
}

// Each team ends on the same row that adds to it: an open face, then the verb
// where a name would stand. A missing seat is that row with the gap named.
function AddRow({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <li className="dc-row">
      <span className="dc-seat">
        <span className="dc-face dc-face-open" aria-hidden="true">
          <Plus />
        </span>
        <span className="dc-row-text">{children}</span>
      </span>
    </li>
  );
}

// The face is the seat's picture. Engagement is in the words under the
// name, so the dot on the face only repeats it for the eye.
function Face({
  name,
  identity,
  engaged,
}: Readonly<{ name: string; identity: string; engaged?: boolean }>) {
  return (
    <span className="dc-face" aria-hidden="true">
      <Avatar name={name} identity={identity} />
      {engaged && <span className="dc-face-engaged" />}
    </span>
  );
}

// A contact's row is one button, so the button raises the mark's tip on
// focus. A second tab stop inside it would nest one control in another.
function ContactRow({
  seat,
  seatExtras,
}: Readonly<{
  seat: CommitteeSeatRow;
  seatExtras?: (contactId: string, name: string) => SeatExtras;
}>) {
  const t = useT();
  const name = seat.name ?? t("coverage.seatWithheld");
  const extras = seatExtras?.(seat.key, name);
  const added = extras?.added ?? false;
  const { ref, trigger, tip } = useDetailTooltip<HTMLButtonElement>(
    t("deal.committee.added"),
    false,
  );
  return (
    <li className="dc-row">
      <button
        type="button"
        className="dc-seat dc-seat-open"
        onClick={() => navigate({ screen: "contacts", id: seat.key })}
        {...(added ? { ref, ...trigger } : {})}
      >
        <Face name={name} identity={seat.key} engaged={seat.engaged} />
        <span className="dc-row-text">
          <span className="dc-row-name">
            {name}
            {added && (
              <>
                {" "}
                <AddedMark />
              </>
            )}
          </span>
          <span className="dc-row-sub">{seat.sub}</span>
        </span>
      </button>
      {added && tip}
      <RowVerbs>{extras?.verbs}</RowVerbs>
    </li>
  );
}

// The violet mark says an agent of ours chose this seat. The hidden words say
// so for a reader who cannot see the glyph.
function AddedMark() {
  const t = useT();
  return (
    <span className="dc-added">
      <SparksGlyph />
      <span className="sr-only">{t("deal.committee.added")}</span>
    </span>
  );
}

// A colleague's row is no control, so the mark takes its own tab stop.
function ColleagueName({
  name,
  added,
}: Readonly<{ name: string; added: boolean }>) {
  const t = useT();
  const { ref, trigger, tip } = useDetailTooltip<HTMLSpanElement>(
    t("deal.committee.added"),
  );
  return (
    <span className="dc-row-name">
      {name}
      {added && (
        <>
          {" "}
          <span ref={ref} className="dc-added" {...trigger}>
            <SparksGlyph />
            <span className="sr-only">{t("deal.committee.added")}</span>
          </span>
          {tip}
        </>
      )}
    </span>
  );
}

function RowVerbs({ children }: Readonly<{ children?: ReactNode }>) {
  return children ? <span className="dc-row-verbs">{children}</span> : null;
}

/**
 * The line under the committee: how many are named and how many of them we
 * are in touch with. It is in warning ink while a seat is missing or one seat
 * carries the deal. None until the read has named somebody.
 */
export function committeeFoot(
  coverage: DealCoverage | undefined,
  withheld: boolean,
  t: Translator,
  locale: Locale,
): Readonly<{ text: string; warn: boolean }> | undefined {
  const committee = committeeOf(coverage, withheld);
  if (committee.state !== "read" || committee.named === 0) {
    return undefined;
  }
  return {
    text: t("deal.committee.foot", {
      named: formatNumber(committee.named, locale),
      engaged: formatNumber(committee.engaged, locale),
    }),
    warn: committee.gaps > 0 || committee.named <= 1,
  };
}
