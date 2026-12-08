// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Mail, MailPlus, Send } from "lucide-react";
import type { ReactNode, RefObject } from "react";
import {
  type ActivityMoment,
  activityAge,
  activityAgo,
} from "../format/activitywhen";
import {
  formatDayMonthNearYear,
  formatMoneyWhole,
  formatNumber,
  MONEY_ABSENT,
} from "../format/format";
import { formatMoneyOrWord } from "../format/moneyword";
import { type Locale, useLocale, useT } from "../i18n";
import { dealRoleLabel } from "../lib/recordlabels";
import { AppLink } from "./applink";
import { Avatar, Badge } from "./atoms";
import { DealCardClose } from "./dealcardclose";
import { DealOwner, handOnTo } from "./dealowner";
import { IconAction } from "./iconaction";
import { OverflowMenu } from "./overflowmenu";
import type { BoardDeal } from "./pipelineboard";
import { Popover } from "./popover";
import { ProbabilityRing } from "./probabilityring";
import { FieldGuard } from "./rbac";
import { Chip } from "./readings";
import { useTooltip, useTruncationTooltipAround } from "./tooltip";

// One deal, as a card on the pipeline board (pipelineboard.tsx draws the board).
// The card's vocabulary — `BoardDeal` — stays with the board, because a column
// is a list of them and the board is what a caller assembles.

export type BoardDealMail = ActivityMoment & {
  measuredAt: number;
  /** Null on a logged email that named no direction. */
  direction: "inbound" | "outbound" | null;
};

/**
 * The verbs a rep reaches for on a card without opening the deal. The card
 * draws the mail verb beside the deal's main contact; the summary and the task
 * are items of the caller's "…" menu. One the caller leaves out is absent
 * rather than refused: whether a reader may write mail is the screen's call.
 */
export type DealCardActions = Readonly<{
  onSummary?: () => void;
  onEmail?: () => void;
  onAddTask?: () => void;
  /** The items of the head's "…" menu; a staged card draws none. */
  menu?: ReactNode;
}>;

/** What a caller hangs on every card of a board, keyed by the deal. */
export type DealCardHooks = Readonly<{
  /** Each card's mail flyout — see `DealCard`'s `mailAside`. */
  mailAside?: (deal: BoardDeal) => ReactNode;
  /** Each card's verbs — see `DealCard`'s `actions`. */
  cardActions?: (deal: BoardDeal) => DealCardActions | undefined;
}>;

/**
 * The company's name on a deal card, in the four readings a company has.
 *
 * Withheld is the MASK — the same `FieldGuard` control the deals table's
 * company cell draws, so one refusal has one spelling wherever it is read. A
 * name that could not be read says so, in the same words the shared reference
 * resolver uses for its own failed read. A company the caller named takes its
 * name; its mark leads the card's head. Only a deal that names no company draws nothing, which is
 * the one reading an empty slot states truthfully.
 */
function DealCardCompany({
  deal,
  onOpen,
}: Readonly<{
  deal: BoardDeal;
  // The same press hook the deal's own link takes, for the same reason: a
  // click that ends a drag is not a click on the company either, and a card
  // that suppressed one link and not the other would open the account a rep
  // was only moving.
  onOpen?: (deal: BoardDeal, event: React.MouseEvent) => void;
}>) {
  const t = useT();
  if (deal.companyWithheld) {
    return (
      <span className="deal-company">
        <FieldGuard mode="masked" />
      </span>
    );
  }
  if (deal.companyUnreadable) {
    return (
      <span className="deal-company">
        <span className="deal-company-name">{t("ref.nameLoadFailed")}</span>
      </span>
    );
  }
  if (!deal.company) {
    return null;
  }
  return (
    <span className="deal-company">
      {deal.companyHref ? (
        // The company's own door, beside the deal's. The whole card used to be
        // one anchor to the deal, so a rep looking at a board of deals could
        // not reach the account behind any of them without opening a deal
        // first.
        //
        // stopPropagation keeps the click off the card's stretched anchor.
        // preventDefault would be wrong: it would leave the card's own
        // navigation to fire while this link did nothing.
        <AppLink
          className="deal-company-name deal-company-link"
          href={deal.companyHref}
          onClick={(event) => {
            event.stopPropagation();
            onOpen?.(deal, event);
          }}
        >
          {deal.company}
        </AppLink>
      ) : (
        <span className="deal-company-name">{deal.company}</span>
      )}
    </span>
  );
}

/**
 * When mail last moved on this deal: at the foot of the card, and in the deals
 * table's own column, which is why it is exported — one chip, one flyout, on
 * both views of the same deal.
 *
 * The one line a rep triages a column by after the money: a deal they wrote
 * to ten days ago with no reply and a deal the buyer wrote to yesterday sit in
 * the same stage and are not the same deal. The glyph says which way the last
 * mail went, the words say how long ago, and the name of the chip is spoken to
 * a screen reader rather than drawn — a sighted reader knows an envelope.
 *
 * With an `aside` it is the trigger of a hover flyout — the last few messages,
 * for a reader who wants the subjects without opening the deal — and without
 * one it is plain text. The flyout's CONTENT is the caller's, because it is
 * read from the timeline and this tier fetches nothing.
 */
export function DealMailChip({
  mail,
  aside,
  zone,
  quiet,
}: Readonly<{
  mail: BoardDealMail;
  aside?: ReactNode;
  zone: string;
  /** Glyph and words without the pill, for a card's flag line, where a pill
   *  would outweigh the alarm badges beside it. */
  quiet?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const shortDay = (at: string, dayLocale: Locale, zone: string) =>
    formatDayMonthNearYear(at, dayLocale, zone, new Date(mail.measuredAt));
  // A Chip: one fact about the record, its glyph naming the kind. It is dense
  // to sit at the badges' geometry, like the pill a company's domain is.
  const Glyph = mail.direction === "outbound" ? Send : Mail;
  const ago = activityAgo(mail, mail.measuredAt, t, locale, zone, shortDay);
  const label = (
    <>
      <span className="sr-only">{t("deal.lastMail")}: </span>
      {quiet ? (
        <span className="deal-mail-quiet">
          <Glyph aria-hidden="true" />
          {ago}
        </span>
      ) : (
        <Chip icon={Glyph} dense>
          {ago}
        </Chip>
      )}
    </>
  );
  if (!aside) {
    return <span className="deal-mail">{label}</span>;
  }
  return (
    <Popover label={label} className="deal-mail" onHover>
      {aside}
    </Popover>
  );
}

/**
 * What is wrong with the deal, and when mail last moved: one line under the
 * figure, drawn only when there is something to say. A healthy deal nobody
 * has mailed about draws no line at all.
 */
function DealCardFlags({
  zone,
  deal,
  mailAside,
}: Readonly<{
  deal: BoardDeal;
  zone: string;
  mailAside?: (deal: BoardDeal) => ReactNode;
}>) {
  const t = useT();
  const { locale } = useLocale();
  if (!deal.stalled && !deal.lastEmail && !deal.singleThreaded) {
    return null;
  }
  return (
    <span className="deal-flags-line">
      {deal.stalled && (
        <span className="deal-stall">
          <Badge tone="warning">{t("deal.stalledBadge")}</Badge>
          {/* How long it has sat is the size of the stall, and only then: on
              a healthy card the number is a fact nobody acts on. */}
          <span className="deal-age">
            {activityAge(
              {
                at: deal.idleSince,
                precision: deal.idleSincePrecision ?? "instant",
              },
              deal.measuredAt,
              locale,
              zone,
            )}
          </span>
        </span>
      )}
      {deal.singleThreaded && (
        <Badge tone="danger">{t("deal.singleThreaded")}</Badge>
      )}
      {deal.lastEmail && (
        <DealMailChip
          quiet
          zone={zone}
          mail={deal.lastEmail}
          aside={mailAside?.(deal)}
        />
      )}
    </span>
  );
}

/**
 * The one person a rep reaches on this deal, under a hairline: their name, how
 * many more sit on the committee, their buying role, and the mail verb. A deal
 * with nobody seated draws no line.
 */
function DealCardContact({
  deal,
  onEmail,
}: Readonly<{ deal: BoardDeal; onEmail?: () => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const person = deal.mainContact;
  if (!person) {
    return null;
  }
  const role = person.role ? dealRoleLabel(person.role, t) : "";
  return (
    <span className="deal-contact">
      <span className="deal-contact-text">
        <span className="deal-contact-name">{person.name}</span>
        {person.others > 0 && (
          <span className="deal-contact-more">
            {" "}
            {t("deal.card.moreContacts", {
              count: formatNumber(person.others, locale),
            })}
          </span>
        )}
        {role && <span> · {role}</span>}
      </span>
      {onEmail && (
        <span className="deal-actions">
          <IconAction
            inline
            variant="ghost"
            label={t("deal.card.email", { name: deal.name })}
            // Not the bare envelope: the mail line above draws that glyph for
            // mail RECEIVED, and one glyph for two things is a wrong press.
            icon={<MailPlus aria-hidden="true" />}
            onClick={onEmail}
          />
        </span>
      )}
    </span>
  );
}

/**
 * Who the deal is with, as the card's title: the company's mark and name, and
 * the deal's own name under it. The deal's name is the stretched link, so the
 * whole card still opens the deal. Without a company the deal's name is the
 * title alone.
 */
function DealCardTitle({
  deal,
  href,
  onOpen,
  nameTip: {
    ref: dealLink,
    // No `aria-describedby`: the link's own name is already the whole name.
    trigger: { onPointerEnter, onPointerLeave, onFocus, onBlur: hideName },
    tip: nameTip,
  },
}: Readonly<{
  deal: BoardDeal;
  href: string;
  onOpen?: (deal: BoardDeal, event: React.MouseEvent) => void;
  nameTip: ReturnType<typeof useTruncationTooltipAround<HTMLAnchorElement>>;
}>) {
  const named = Boolean(
    deal.company || deal.companyWithheld || deal.companyUnreadable,
  );
  return (
    <>
      {deal.company && (
        <Avatar
          name={deal.company}
          identity={deal.companyId}
          src={deal.companyLogoUrl}
        />
      )}
      <span className="deal-title">
        {named && <DealCardCompany deal={deal} onOpen={onOpen} />}
        {/* The deal's own door, stretched over the card by CSS. It carries the
            NAME, so the link's accessible name is the deal a reader opens. */}
        <AppLink
          ref={dealLink}
          className={
            named ? "deal-name deal-open deal-sub" : "deal-name deal-open"
          }
          href={href}
          // The press handler rides the ANCHOR: the card would also catch the
          // company link's bubbled click and refuse a navigation asked for.
          onClick={(event) => onOpen?.(deal, event)}
          // A press anywhere on the card focuses this link through its
          // stretched `::after`; only keyboard focus asks for the name's tip.
          onFocus={(event) => {
            if (event.currentTarget.matches(":focus-visible")) onFocus(event);
          }}
          onBlur={hideName}
        >
          {/* The hover rides the name's own box: on the link it would ride the
              stretched `::after`, and the whole card would raise the tip. */}
          <span
            className="deal-name-text"
            onPointerEnter={onPointerEnter}
            onPointerLeave={() => {
              onPointerLeave();
              // Focus a press gave the link does not hold a hover's tip up.
              if (dealLink.current?.matches(":focus:not(:focus-visible)")) {
                hideName();
              }
            }}
          >
            {deal.name}
          </span>
        </AppLink>
      </span>
      {nameTip}
    </>
  );
}

/**
 * The deal's probability ring, and on hover why the deal has that figure. It
 * takes no tab stop: the card's link holds the one tab stop, and the deal's
 * details say the same reason beside the figure.
 */
function DealProbability({
  percent,
  reason,
  dealLink,
}: Readonly<{
  percent: number;
  reason?: string;
  dealLink: RefObject<HTMLAnchorElement | null>;
}>) {
  const { ref, trigger, tip } = useTooltip<HTMLSpanElement>(reason ?? "");
  const press = handOnTo(dealLink);
  if (!reason) {
    return <ProbabilityRing percent={percent} />;
  }
  return (
    <span className="deal-probability" ref={ref} {...trigger} {...press}>
      <ProbabilityRing percent={percent} />
      {tip}
    </span>
  );
}

/**
 * One deal, as a card on the board.
 *
 * NO TAG STRIP. How a deal is filed is a fact about the record, not about the
 * work in front of the reader, and a board is scanned. What stays is what a
 * reader triages by: who it is with, what it is worth and when it closes,
 * what is wrong with it, and who to reach. Each line keeps its place on every
 * card, so a column reads straight down.
 */
export function DealCard({
  deal,
  href,
  zone,
  onOpen,
  mailAside,
  actions,
  dragHandlers,
  standing,
  closed,
}: Readonly<{
  deal: BoardDeal;
  /** The record calendar for close dates and ages, shared with the timeline. */
  zone: string;
  /** A link preserves new-tab and copy actions; this tier receives its route. */
  href: string;
  /**
   * What a press does BESIDE following the link, and the reason the event
   * comes with it: the board's card is draggable, and the click that ends a
   * drag must not also navigate. A caller that needs to refuse the press calls
   * `preventDefault` on the event it is handed.
   */
  onOpen?: (deal: BoardDeal, event: React.MouseEvent) => void;
  /**
   * What the mail line reveals on hover: the deal's last few messages, read
   * by the caller from the timeline. Given, the line becomes a flyout's
   * trigger; absent, it stays a line of text. See `DealMailChip`.
   */
  mailAside?: (deal: BoardDeal) => ReactNode;
  /** The card's verbs. See `DealCardActions`. */
  actions?: DealCardActions;
  dragHandlers?: {
    draggable: true;
    onDragStart: (event: React.DragEvent) => void;
  };
  /** Stage and seat, for a card off the board; a board column says the stage. */
  standing?: ReactNode;
  /** A closed deal's day, worded; null when no day was recorded. */
  closed?: string | null;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const nameTip = useTruncationTooltipAround<HTMLAnchorElement>(deal.name);
  const dealLink = nameTip.ref;
  const menu = deal.staged ? undefined : actions?.menu;
  // No `stalled` class: the warning Badge says it in words, and an edge stripe
  // saying the same thing is one statement drawn twice.
  const classes = [
    "deal-card",
    deal.staged ? "staged" : "",
    deal.archived ? "archived" : "",
  ]
    .filter(Boolean)
    .join(" ");
  return (
    // A div with a STRETCHED anchor inside it, not one anchor around
    // everything: the card also carries the company's link, and an anchor
    // inside an anchor is invalid markup the browser silently unnests.
    <div className={classes} data-deal={deal.id} {...dragHandlers}>
      {/* Staged and archived are about the CARD rather than the deal's
          health, so they alone lead it. */}
      {(deal.staged || deal.archived) && (
        <span className="deal-flags">
          {deal.staged && <Badge tone="ai">{t("deal.staged")}</Badge>}
          {deal.archived && <Badge>{t("deal.archived")}</Badge>}
        </span>
      )}
      <span className="deal-head">
        <DealCardTitle
          deal={deal}
          href={href}
          onOpen={onOpen}
          nameTip={nameTip}
        />
        {deal.owner && <DealOwner owner={deal.owner} dealLink={dealLink} />}
        {menu !== undefined && (
          <span className="deal-actions">
            <OverflowMenu
              inline
              label={t("record.moreActionsFor", { subject: deal.name })}
            >
              {menu}
            </OverflowMenu>
          </span>
        )}
      </span>
      <span className="deal-figure">
        {/* Whole, not abbreviated: a card holds one figure, and the column's
            band sums the stage in the same form. */}
        <span className="deal-worth">
          <span className="deal-value">
            {formatMoneyOrWord(
              deal.valueMinor,
              deal.currency,
              locale,
              MONEY_ABSENT,
              formatMoneyWhole,
            )}
          </span>
          {deal.probabilityPct != null && (
            <DealProbability
              percent={deal.probabilityPct}
              reason={deal.probabilityReason}
              dealLink={dealLink}
            />
          )}
        </span>
        <DealCardClose deal={deal} closed={closed} zone={zone} />
      </span>
      {standing != null && <span className="deal-standing">{standing}</span>}
      <DealCardFlags zone={zone} deal={deal} mailAside={mailAside} />
      <DealCardContact deal={deal} onEmail={actions?.onEmail} />
    </div>
  );
}
