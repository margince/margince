// The preparation plan: what to DO in the room.
//
// One surface, no panels. The outcome to earn is the headline and what they
// asked for sits under it. The moves follow as one numbered run.

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { Badge } from "../../design-system/atoms";
import { Heading, type HeadingElement } from "../../design-system/heading";
import { SparksGlyph } from "../../design-system/sparksmark";
import { Voice, type VoiceKind } from "../../design-system/voice";
import { VoiceBlock } from "../../design-system/voiceblock";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { firstCitations, SentenceList } from "../citations";
import { PlainFact, PlainFacts } from "./plainfacts";
import { GlanceLine, sectionOf } from "./sections";

type MeetingBrief = components["schemas"]["MeetingBrief"];
type MeetingPlan = NonNullable<MeetingBrief["plan"]>;
type BriefSentence = components["schemas"]["CompanyBriefSentence"];

type OpenRecord = (entityType: string, entityId: string) => void;

// Opens a cited message in the host's own email drawer. Threaded beside
// onOpenRecord for the same reason: the brief cites the conversations it was
// written from, and a citation that names a message should open it.
type OpenEmail = (activityId: string) => void;

type Opens = Readonly<{ onOpenRecord: OpenRecord; onOpenEmail?: OpenEmail }>;

// One cited claim, with its receipts. The brief's own renderer rather than a
// second spelling of a citation.
function Claim({
  kind,
  sentence,
  onOpenRecord,
  onOpenEmail,
}: Opens &
  Readonly<{
    kind: VoiceKind;
    sentence: BriefSentence;
  }>) {
  return (
    <SentenceList
      quiet
      kind={kind}
      sentences={[sentence]}
      onOpenRecord={onOpenRecord}
      onOpenEmail={onOpenEmail}
      natures={false}
    />
  );
}

// A part's small label. Indigo with the ✦ where the model wrote the part, so the
// claim of authorship rides the label instead of a tinted box around it.
export function Mark({
  children,
  tone,
  as = "h3",
}: Readonly<{
  children: ReactNode;
  tone?: "ai" | "warning";
  as?: HeadingElement;
}>) {
  return (
    <Heading
      size="xxsmall"
      as={as}
      className={tone ? `mb-mark mb-mark-${tone}` : "mb-mark"}
    >
      {tone === "ai" && <SparksGlyph />}
      {children}
    </Heading>
  );
}

// The outcome to earn, set as the brief's headline. Without a plan objective the
// goal section takes the place, since it answers the same question.
export function Headline({
  brief,
  onOpenRecord,
  onOpenEmail,
}: Opens & Readonly<{ brief: MeetingBrief }>) {
  const t = useT();
  const plan = brief.plan;
  const objective = plan?.objective;
  if (plan && objective) {
    return (
      <section data-testid="meeting-headline">
        <VoiceBlock
          label={
            <Mark tone={plan.generated_by === "model" ? "ai" : undefined}>
              {t("contact.meeting.objective")}
            </Mark>
          }
        >
          <Claim
            kind="suggestion"
            sentence={objective.sentence}
            onOpenRecord={onOpenRecord}
            onOpenEmail={onOpenEmail}
          />
          <Voice inline>{objective.caveat}</Voice>
        </VoiceBlock>
      </section>
    );
  }
  const goal = sectionOf(brief, "goal");
  if (!goal) {
    return null;
  }
  return (
    <section data-testid="meeting-headline">
      <VoiceBlock
        label={
          <Mark tone={brief.generated_by === "model" ? "ai" : undefined}>
            {t("contact.meeting.goal")}
          </Mark>
        }
      >
        <SentenceList
          quiet
          kind="suggestion"
          natures={false}
          sourcesOnce
          sentences={goal.sentences}
          onOpenRecord={onOpenRecord}
          onOpenEmail={onOpenEmail}
        />
      </VoiceBlock>
    </section>
  );
}

// What this meeting is about: what they want, in their own words, over the
// meeting itself. No sources: the parts under it carry the citations, and the
// glance line restates the meeting the drawer is open on.
export function About({ brief }: Readonly<{ brief: MeetingBrief }>) {
  const t = useT();
  const plan = brief.plan;
  const glance = sectionOf(brief, "header");
  if (!plan && !glance) {
    return null;
  }
  // The glance line is the sections writer's, so the ✦ needs both writers.
  const byModel =
    (plan?.generated_by ?? brief.generated_by) === "model" &&
    (!glance || brief.generated_by === "model");
  return (
    <section className="mb-about">
      <Mark tone={byModel ? "ai" : undefined}>
        {t("contact.meeting.about")}
      </Mark>
      {plan?.intent && (
        <PlainFacts sentences={[plan.intent.sentence]} citations="none" />
      )}
      {/* Only a plan can say nobody stated a request. A brief without one
          came from a server that does not look. */}
      {plan && !plan.intent && (
        <p className="mb-sub">{t("contact.meeting.aboutUnstated")}</p>
      )}
      <GlanceLine brief={brief} />
    </section>
  );
}

// The moves, in the order the meeting runs: open, ask, then the one watch-out.
// One numbered run, so a reader holds a sequence rather than four boxes.
export function PlanRun({
  plan,
  onOpenRecord,
  onOpenEmail,
}: Opens & Readonly<{ plan: MeetingPlan }>) {
  const t = useT();
  const { locale } = useLocale();
  const steps = [
    ...(plan.opening ? ["opening"] : []),
    ...plan.questions.map(() => "question"),
    ...(plan.top_risk ? ["risk"] : []),
  ];
  if (steps.length === 0) {
    return null;
  }
  const tone = plan.generated_by === "model" ? "ai" : undefined;
  // The opening usually rests on the conversation the objective cites.
  const [, openingCites] = firstCitations([
    plan.objective?.sentence.evidence ?? [],
    plan.opening?.evidence ?? [],
  ]);
  const questionCites = firstCitations(plan.questions.map((q) => q.evidence));
  const opens = { onOpenRecord, onOpenEmail };
  // Steps count from the opening, which is first when the plan has one.
  const first = plan.opening ? 2 : 1;
  const number = (step: number) => (
    <span className="mb-n" aria-hidden="true">
      {formatNumber(step, locale)}
    </span>
  );
  return (
    <section>
      <Heading size="small" as="h3" className="mb-h">
        {t("contact.meeting.plan")}
      </Heading>
      <ol className="mb-run" data-by={plan.generated_by}>
        {plan.opening && (
          <li>
            {number(1)}
            <div>
              <VoiceBlock
                label={
                  <Mark tone={tone} as="h4">
                    {t("contact.meeting.openWith")}
                  </Mark>
                }
              >
                <Claim
                  kind="suggestion"
                  sentence={{ ...plan.opening, evidence: openingCites ?? [] }}
                  {...opens}
                />
              </VoiceBlock>
            </div>
          </li>
        )}
        {plan.questions.map((question, index) => (
          <li key={question.ask}>
            {number(first + index)}
            <div>
              <VoiceBlock
                label={
                  <>
                    {index === 0 && (
                      <Mark tone={tone} as="h4">
                        {t("contact.meeting.questions")}
                      </Mark>
                    )}
                    <p className="mb-q">{question.ask}</p>
                  </>
                }
              >
                <Claim
                  kind="insight"
                  sentence={{
                    text: question.why,
                    evidence: questionCites[index] ?? [],
                  }}
                  {...opens}
                />
                <p className="mb-sub">
                  <em>{t("contact.meeting.question.listenFor")}</em>{" "}
                  <span>{question.listen_for}</span>
                </p>
              </VoiceBlock>
            </div>
          </li>
        ))}
        {plan.top_risk && (
          <li>
            {number(first + plan.questions.length)}
            <div>
              <VoiceBlock
                label={
                  // A composed plan's watch-out takes the warning ink; a model's
                  // keeps the writer's, like every other label it wrote.
                  <Mark tone={tone ?? "warning"} as="h4">
                    {t("contact.meeting.beReady")}
                  </Mark>
                }
              >
                <Claim
                  kind="insight"
                  sentence={plan.top_risk.text}
                  {...opens}
                />
              </VoiceBlock>
              <SayShowAvoid response={plan.top_risk.response_plan} />
            </div>
          </li>
        )}
      </ol>
    </section>
  );
}

type ResponsePlan = NonNullable<MeetingPlan["top_risk"]>["response_plan"];

function SayShowAvoid({ response }: Readonly<{ response: ResponsePlan }>) {
  const t = useT();
  return (
    <dl className="mb-ssa">
      <div>
        <dt>{t("contact.meeting.say")}</dt>
        <dd>{response.say}</dd>
      </div>
      <div>
        <dt>{t("contact.meeting.show")}</dt>
        <dd>{response.show}</dd>
      </div>
      <div data-kind="avoid">
        <dt>{t("contact.meeting.avoid")}</dt>
        <dd>{response.avoid}</dd>
      </div>
    </dl>
  );
}

// What they are likely to ask us, each with the record we expect it from.
//
// Ordered by how likely it is to come up, and shown with its basis rather than
// as a bare list: a hypothesis a reader cannot check is one they either trust
// blindly or ignore, and both are worse than not printing it.
export function LikelyAsks({
  plan,
  name,
  onOpenRecord,
  onOpenEmail,
}: Opens & Readonly<{ plan: MeetingPlan; name?: string }>) {
  const t = useT();
  if (plan.likely_asks.length === 0) {
    return null;
  }
  const cites = firstCitations(
    plan.likely_asks.map((ask) => ask.basis.evidence),
  );
  return (
    <section>
      <Heading size="small" as="h3" className="mb-h">
        {name
          ? t("contact.meeting.likelyAsksFrom", { name })
          : t("contact.meeting.likelyAsks")}
      </Heading>
      <ul className="mb-asks">
        {plan.likely_asks.map((ask, index) => (
          <VoiceBlock
            key={ask.question}
            as="li"
            label={
              <>
                <div className="mb-ask-head">
                  <strong>{ask.question}</strong>
                  <Badge
                    job="status"
                    tone={ask.relevance === "high" ? "warning" : undefined}
                  >
                    {t(`contact.meeting.relevance.${ask.relevance}`)}
                  </Badge>
                </div>
                <PlainFact
                  sentence={{ ...ask.basis, evidence: cites[index] ?? [] }}
                  onOpenRecord={onOpenRecord}
                  onOpenEmail={onOpenEmail}
                />
              </>
            }
          >
            <Voice inline>{ask.prepare}</Voice>
          </VoiceBlock>
        ))}
      </ul>
    </section>
  );
}

// The moments that still bear on today, oldest first, on one line that ends at
// this meeting.
export function CompanyArc({
  plan,
  company,
  onOpenRecord,
  onOpenEmail,
  formatDay,
}: Opens &
  Readonly<{
    plan: MeetingPlan;
    company?: string;
    formatDay: (utcIso: string) => string;
  }>) {
  const t = useT();
  if (plan.company_arc.length === 0) {
    return null;
  }
  return (
    <section>
      <Heading size="small" as="h3" className="mb-h">
        {company
          ? t("contact.meeting.arcWith", { company })
          : t("contact.meeting.arc")}
      </Heading>
      <ol className="mb-line">
        {plan.company_arc.map((moment) => (
          <li key={`${moment.from}-${moment.title}`}>
            <time dateTime={moment.from}>{formatDay(moment.from)}</time>
            {moment.title && <strong>{moment.title}</strong>}
            <PlainFact
              sentence={moment.summary}
              onOpenRecord={onOpenRecord}
              onOpenEmail={onOpenEmail}
            />
          </li>
        ))}
        <li data-now>
          <strong>{t("contact.meeting.arcNow")}</strong>
        </li>
      </ol>
    </section>
  );
}
