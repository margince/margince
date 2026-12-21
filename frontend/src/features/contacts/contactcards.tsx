import { ClipboardCheck, Handshake, Lightbulb } from "lucide-react";
import { type ReactNode, useState } from "react";
import type { components } from "../../api/schema";
import { DismissClaimButton } from "../../components/claimdismiss";
import { OpenTaskRow, openTaskOf } from "../../components/opentaskrow";
import { TaskDetailDialog, useTaskUpdate } from "../../components/taskactions";
import { Badge, Button, Checkbox } from "../../design-system/atoms";
import {
  OverviewCard,
  OverviewList,
  OverviewRow,
} from "../../design-system/overviewcard";
import { Panel, PanelRow } from "../../design-system/panel";
import { badgeTone } from "../../design-system/readingtone";
import { Voice } from "../../design-system/voice";
import { useNow } from "../../format/now";
import { type Translator, useLocale, useT } from "../../i18n";
import { companyTabRoute } from "../../lib/companytab";
import { useCompanyZone } from "../../lib/companyzone";
import { useHiddenCoreFeatures } from "../../lib/corefeatures";
import { useSourceOpener } from "../../lib/opensource";
import { navigate } from "../../lib/router";
import { displayedSubject, subjectByMargince } from "../../lib/systemdisplay";
import { useViewerZone } from "../../lib/viewerzone";
import { worklistKey } from "../../lib/workkeys";
import { AutoKeptLine, LooksKeptLine } from "./claimlookskept";
import { TakenOverLine, TakeOverPromiseButton } from "./claimtakeover";
import { omitted } from "./contact360";
import { ContactClaimsReview, claimsForReview } from "./contactclaimsreview";
import {
  commitmentRows,
  type OverviewRow as Row,
  relatedDealsCard,
  understandingCaptured,
  understandingRows,
} from "./contactoverview.rows";
import {
  commitmentAnchor,
  lastTaskBeforeCap,
  owedTasks,
} from "./contactpromises";

// Three of the overview's four cards; What was said is contactmemory.tsx.
// Each reads what the 360 already assembled, so none can show a record the
// page beside it is withholding.

type Contact360 = components["schemas"]["Contact360"];
type Task = NonNullable<Contact360["next_steps"]>["data"][number];
type Claim = NonNullable<Contact360["claims"]>[number];

export function ContactCommitmentsCard({
  view,
  firstName,
  onAllTasks,
}: Readonly<{ view: Contact360; firstName: string; onAllTasks: () => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const nowMs = useNow(60_000);
  const taskUpdate = useTaskUpdate([
    ["contact360", view.contact.id],
    worklistKey,
  ]);
  const [openTask, setOpenTask] = useState<Task | null>(null);
  const openerFor = useSourceOpener();
  const claimsWithheld = omitted(view, "claims");
  const tasksWithheld = omitted(view, "next_steps");
  const tasks = tasksWithheld ? [] : owedTasks(view);
  const rows = claimsWithheld
    ? []
    : commitmentRows(view, firstName, { nowMs, t, locale, zone });
  const claims = claimsWithheld ? [] : (view.claims ?? []);
  const hasReview = claimsForReview(claims).length > 0;
  return (
    <>
      <OverviewCard
        title={t("record.commitments")}
        action={
          <CardLink onPress={onAllTasks}>{t("record.allTasks")}</CardLink>
        }
        // A card with nothing promised on a record whose mail holds no promise
        // is correct, not a gap.
        glyph={ClipboardCheck}
        empty={
          claimsWithheld && tasksWithheld
            ? t("state.withheld")
            : t("contact.loops.empty")
        }
        foot={commitmentsFoot(view, t)}
      >
        {(tasks.length > 0 || rows.length > 0 || hasReview) && (
          <>
            {(tasks.length > 0 || rows.length > 0) && (
              <OverviewList>
                {tasks.map((task) => (
                  <OpenTaskRow
                    key={task.id}
                    id={commitmentAnchor(task.id)}
                    task={openTaskOf(
                      task,
                      view.as_of,
                      t("task.untitled"),
                      companyZone,
                    )}
                    asOf={view.as_of}
                    taskUpdate={taskUpdate}
                    title={
                      <Button
                        variant="link"
                        align="start"
                        className="pe-card-open"
                        onClick={() => setOpenTask(task)}
                      >
                        {subjectByMargince(task) ? (
                          <Voice as="span">
                            {displayedSubject(task) ?? t("task.untitled")}
                          </Voice>
                        ) : (
                          <span>
                            {displayedSubject(task) ?? t("task.untitled")}
                          </span>
                        )}
                      </Button>
                    }
                    note={taskNote(claims, task.id, t)}
                  />
                ))}
                {rows.map((row) => (
                  <OverviewRow
                    key={row.key}
                    id={commitmentAnchor(row.key)}
                    // A read of the promise's done state, never a write.
                    lead={
                      <Checkbox
                        label={<span className="sr-only">{row.title}</span>}
                        checked={row.tick === true}
                        disabled
                      />
                    }
                    title={row.title}
                    sub={loopSub(row, view.contact.id)}
                    right={rowPill(row)}
                  />
                ))}
              </OverviewList>
            )}
            <ContactClaimsReview
              claims={claims}
              dismiss={(id) => <DismissClaimButton id={id} />}
            />
          </>
        )}
      </OverviewCard>
      {openTask && (
        <TaskDetailDialog
          activityId={openTask.id}
          openerFor={openerFor}
          readOnly={openTask.writable !== true}
          onClose={() => setOpenTask(null)}
          update={taskUpdate}
        />
      )}
    </>
  );
}

// What the card cannot show: a part withheld from this reader, or filed
// tasks past the read's cap, which All tasks lists.
function commitmentsFoot(view: Contact360, t: Translator): string | undefined {
  const claimsWithheld = omitted(view, "claims");
  const tasksWithheld = omitted(view, "next_steps");
  if (claimsWithheld !== tasksWithheld) {
    return t("contact.commitments.partial");
  }
  return lastTaskBeforeCap(view) ? t("contact.commitments.capped") : undefined;
}

// What a conversation promise adds to the task it became: the words it was
// read from, and who took it over. The promise itself is not listed again.
function taskNote(
  claims: readonly Claim[],
  taskId: string,
  t: Translator,
): ReactNode {
  const claim = claims.find(
    (candidate) =>
      candidate.task_activity_id === taskId && candidate.status !== "dismissed",
  );
  if (!claim || (!claim.source_quote && !claim.taken_at)) {
    return undefined;
  }
  return (
    <>
      {claim.source_quote && (
        <span className="pe-loop-quote">
          {t("commitment.quote", { quote: claim.source_quote })}
        </span>
      )}
      {claim.taken_at && (
        <TakenOverLine
          takenBy={{ name: claim.taken_by_name ?? null, at: claim.taken_at }}
        />
      )}
    </>
  );
}

// The line under a promise, and below it who took the promise over or the
// verb that lets the reader take it.
function loopSub(row: Row, contactId: string): ReactNode {
  if (!row.takenBy && !row.takeable && !row.looksKept && !row.autoKept) {
    return row.sub;
  }
  return (
    <>
      {row.sub}
      {row.takenBy && <TakenOverLine takenBy={row.takenBy} />}
      {row.autoKept && <AutoKeptLine id={row.key} autoKept={row.autoKept} />}
      {row.looksKept && (
        <LooksKeptLine id={row.key} looksKept={row.looksKept} />
      )}
      {row.takeable && (
        <TakeOverPromiseButton id={row.key} contactId={contactId} />
      )}
    </>
  );
}

export function ContactRelatedDealsCard({
  view,
  onOpenDeals,
}: Readonly<{ view: Contact360; onOpenDeals: () => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  const card = relatedDealsCard(view, t, locale, readerZone);
  const disabled = useHiddenCoreFeatures();
  const title = t("contact.card.relatedDeals");
  if (disabled.includes("deals")) {
    return null;
  }
  if (card.state === "withheld") {
    return (
      <OverviewCard
        title={title}
        glyph={Handshake}
        empty={t("contact.commercial.withheld")}
      />
    );
  }
  // A deal on the employer alone is not this contact's, so the card names
  // none. The company's own Deals tab is one press away.
  const employer = view.contact.employer;
  return (
    <OverviewCard
      title={title}
      action={
        <CardLink onPress={onOpenDeals}>{t("contact.card.deals")}</CardLink>
      }
      glyph={Handshake}
      empty={t("contact.commercial.noDeal")}
      emptyAction={
        employer && (
          <CardLink
            onPress={() =>
              navigate(companyTabRoute(employer.company_id, "deals"))
            }
          >
            {t("contact.card.companyDeals")}
          </CardLink>
        )
      }
      foot={card.foot?.text}
      footTone={card.foot?.tone === "warning" ? "warn" : undefined}
    >
      {card.rows.length > 0 && (
        <OverviewList>
          {card.rows.map((row) => (
            <OverviewRow
              key={row.key}
              title={
                <Button
                  variant="link"
                  align="start"
                  className="pe-card-open"
                  onClick={() => navigate({ screen: "deals", id: row.dealId })}
                >
                  {row.title}
                </Button>
              }
              sub={row.sub}
              right={row.value}
              figure
            />
          ))}
        </OverviewList>
      )}
    </OverviewCard>
  );
}

export function ContactUnderstandingCard({
  view,
  firstName,
  onCorrect,
}: Readonly<{ view: Contact360; firstName: string; onCorrect: () => void }>) {
  const t = useT();
  const rows = understandingRows(view, t);
  // Three "nothing captured yet" rows say one thing, so the card says it once.
  const captured = understandingCaptured(view);
  return (
    <OverviewCard
      title={t("contact.card.understandingTitle", { name: firstName })}
      action={
        rows && (
          <CardLink onPress={onCorrect}>{t("contact.card.correct")}</CardLink>
        )
      }
      glyph={Lightbulb}
      empty={rows ? t("contact.card.understandingEmpty") : t("state.withheld")}
    >
      {rows && captured && (
        <OverviewList>
          {rows.map((row) => (
            <OverviewRow key={row.key} title={row.title} sub={row.sub} />
          ))}
        </OverviewList>
      )}
    </OverviewCard>
  );
}

/**
 * Everything the extractor read out of this contact's conversations that no
 * one has settled. Each reading sits beside the words it came from, with a way
 * to dismiss one that got it wrong. The Research tab draws it, where
 * Understanding's "Correct something" leads.
 */
/** The claims still open for a verdict; none where the section was withheld. */
export function openClaims(view: Contact360) {
  return omitted(view, "claims")
    ? []
    : (view.claims ?? []).filter((claim) => claim.status === "open");
}

export function ContactClaimReadings({ view }: Readonly<{ view: Contact360 }>) {
  const t = useT();
  const open = openClaims(view);
  if (open.length === 0) {
    return null;
  }
  return (
    <Panel title={t("contact.research.readings")}>
      {open.map((claim) => (
        <PanelRow className="pe-loop" key={claim.id}>
          <span className="pe-loop-body">
            {claim.body}
            {claim.source_quote && (
              <span className="pe-loop-quote t-caption">
                {t("commitment.quote", { quote: claim.source_quote })}
              </span>
            )}
          </span>
          {/* A promise a colleague took over was made; it is theirs now. */}
          {!claim.taken_at && <DismissClaimButton id={claim.id} />}
        </PanelRow>
      ))}
    </Panel>
  );
}

/** The card's one way out, at the end of its title line. */
export function CardLink({
  onPress,
  children,
}: Readonly<{ onPress: () => void; children: string }>) {
  return (
    <Button variant="link" className="pe-card-link" onClick={onPress}>
      {children}
    </Button>
  );
}

/** The row's pill at its right, or nothing when the row has none. */
export function rowPill(row: Row): ReactNode {
  return (
    row.pill && <Badge tone={badgeTone(row.pill.tone)}>{row.pill.text}</Badge>
  );
}
