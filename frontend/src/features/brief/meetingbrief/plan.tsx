// The preparation plan: what to DO in the room.
//
// Ordered as a call plan: what the meeting is about and what they want, what
// to aim for, what to watch, what to ask. The cited sections follow.

import { Target } from "lucide-react";
import type { components } from "../../../api/schema";
import { Badge } from "../../../design-system/atoms";
import { Eyebrow } from "../../../design-system/eyebrow";
import { FactList } from "../../../design-system/factlist";
import { Panel, PanelBody, PanelRow } from "../../../design-system/panel";
import { useT } from "../../../i18n";
import { firstCitations, SentenceList } from "../../records/record360";
import { GlanceLine } from "./sections";

type MeetingBrief = components["schemas"]["MeetingBrief"];
type MeetingPlan = NonNullable<MeetingBrief["plan"]>;
type BriefSentence = components["schemas"]["CompanyBriefSentence"];

type OpenRecord = (entityType: string, entityId: string) => void;

// Opens a cited message in the host's own email drawer. Threaded beside
// onOpenRecord for the same reason: the brief cites the conversations it was
// written from, and a citation that names a message should open it.
type OpenEmail = (activityId: string) => void;

// One cited claim, with its receipts. The brief's own renderer rather than a
// second spelling of a citation.
function Claim({
  sentence,
  onOpenRecord,
  onOpenEmail,
}: Readonly<{
  sentence: BriefSentence;
  onOpenRecord: OpenRecord;
  onOpenEmail?: OpenEmail;
}>) {
  return (
    <SentenceList
      sentences={[sentence]}
      onOpenRecord={onOpenRecord}
      onOpenEmail={onOpenEmail}
      natures={false}
    />
  );
}

// The outcome to earn, and the reminder not to force it.
export function ObjectivePanel({
  plan,
  onOpenRecord,
  onOpenEmail,
}: Readonly<{
  plan: MeetingPlan;
  onOpenRecord: OpenRecord;
  onOpenEmail?: OpenEmail;
}>) {
  const t = useT();
  if (!plan.objective) {
    return null;
  }
  const byModel = plan.generated_by === "model";
  // The opening usually rests on the conversation the objective cites.
  const [, openingCites] = firstCitations([
    plan.objective.sentence.evidence,
    plan.opening?.evidence ?? [],
  ]);
  return (
    <Panel
      title={t("contact.meeting.objective")}
      titleLevel={3}
      tone={byModel ? "ai" : undefined}
    >
      <PanelBody>
        <div className="mb-objective">
          <Target aria-hidden="true" />
          <div>
            <Claim
              sentence={plan.objective.sentence}
              onOpenRecord={onOpenRecord}
              onOpenEmail={onOpenEmail}
            />
            <p className="mb-caveat">{plan.objective.caveat}</p>
          </div>
        </div>
        {plan.opening && (
          <div className="mb-open">
            <Eyebrow as="h4">{t("contact.meeting.openWith")}</Eyebrow>
            <Claim
              sentence={{ ...plan.opening, evidence: openingCites ?? [] }}
              onOpenRecord={onOpenRecord}
              onOpenEmail={onOpenEmail}
            />
          </div>
        )}
      </PanelBody>
    </Panel>
  );
}

// What this meeting is about: what they want, in their own words, over the
// meeting itself. The lead panel, and the only one that says who wrote the
// plan; every panel under it is the same writer's work. The header line is the
// sections writer's, so beside a plan it sits above the panel, out of its tint.
export function AboutPanel({ brief }: Readonly<{ brief: MeetingBrief }>) {
  const t = useT();
  const plan = brief.plan;
  const byModel = (plan?.generated_by ?? brief.generated_by) === "model";
  const header = <GlanceLine brief={brief} />;
  return (
    <>
      {plan && header}
      <Panel
        title={t("contact.meeting.about")}
        titleLevel={3}
        tone={byModel ? "ai" : "accent"}
        // With no plan the goal panel leads the sections and says who wrote them.
        titleAction={
          byModel && plan ? (
            <Badge tone="ai">{t("co.assistant.aiTag")}</Badge>
          ) : undefined
        }
      >
        <PanelBody>
          {/* No sources here: the lead says what they want in one read, and the
              panels under it carry the citations. */}
          {plan?.intent && (
            <SentenceList
              sentences={[plan.intent.sentence]}
              natures={false}
              citations="none"
            />
          )}
          {/* Only a plan can say nobody stated a request. A brief without one
              came from a server that does not look. */}
          {plan && !plan.intent && (
            <p className="mb-caveat">{t("contact.meeting.aboutUnstated")}</p>
          )}
          {!plan && header}
        </PanelBody>
      </Panel>
    </>
  );
}

// What to ask them, ranked, each with why and what to listen for. The why
// carries the question's citations, so it renders as a cited claim.
export function Questions({
  plan,
  onOpenRecord,
  onOpenEmail,
}: Readonly<{
  plan: MeetingPlan;
  onOpenRecord: OpenRecord;
  onOpenEmail?: OpenEmail;
}>) {
  const t = useT();
  if (plan.questions.length === 0) {
    return null;
  }
  const cites = firstCitations(plan.questions.map((q) => q.evidence));
  return (
    <Panel
      title={t("contact.meeting.questions")}
      titleLevel={3}
      tone={plan.generated_by === "model" ? "ai" : undefined}
    >
      {plan.questions.map((question, index) => (
        <PanelRow key={question.ask}>
          <div className="mb-ask">
            <strong>{question.ask}</strong>
            <Claim
              sentence={{ text: question.why, evidence: cites[index] ?? [] }}
              onOpenRecord={onOpenRecord}
              onOpenEmail={onOpenEmail}
            />
            <FactList
              facts={[
                {
                  key: "listen",
                  term: t("contact.meeting.question.listenFor"),
                  value: question.listen_for,
                },
              ]}
            />
          </div>
        </PanelRow>
      ))}
    </Panel>
  );
}

// The moments that still bear on today, oldest first.
export function CompanyArc({
  plan,
  onOpenRecord,
  onOpenEmail,
  formatDay,
}: Readonly<{
  plan: MeetingPlan;
  onOpenRecord: OpenRecord;
  onOpenEmail?: OpenEmail;
  formatDay: (utcIso: string) => string;
}>) {
  const t = useT();
  if (plan.company_arc.length === 0) {
    return null;
  }
  return (
    <Panel
      title={t("contact.meeting.arc")}
      titleLevel={3}
      tone={plan.generated_by === "model" ? "ai" : undefined}
    >
      {plan.company_arc.map((moment) => (
        <PanelRow key={`${moment.from}-${moment.title}`}>
          <div className="mb-arc-row">
            <time className="t-caption" dateTime={moment.from}>
              {formatDay(moment.from)}
            </time>
            <div>
              {moment.title && <strong>{moment.title}</strong>}
              <Claim
                sentence={moment.summary}
                onOpenRecord={onOpenRecord}
                onOpenEmail={onOpenEmail}
              />
            </div>
          </div>
        </PanelRow>
      ))}
    </Panel>
  );
}

// What they are likely to ask us, each with the record we expect it from.
//
// Ordered by how likely it is to come up, and shown with its basis rather than
// as a bare list: a hypothesis a reader cannot check is one they either trust
// blindly or ignore, and both are worse than not printing it.
export function LikelyAsks({
  plan,
  onOpenRecord,
  onOpenEmail,
}: Readonly<{
  plan: MeetingPlan;
  onOpenRecord: OpenRecord;
  onOpenEmail?: OpenEmail;
}>) {
  const t = useT();
  if (plan.likely_asks.length === 0) {
    return null;
  }
  const cites = firstCitations(
    plan.likely_asks.map((ask) => ask.basis.evidence),
  );
  return (
    <Panel
      title={t("contact.meeting.likelyAsks")}
      titleLevel={3}
      tone={plan.generated_by === "model" ? "ai" : undefined}
    >
      {plan.likely_asks.map((ask, index) => (
        <PanelRow key={ask.question}>
          <div className="mb-ask">
            <div className="mb-ask-head">
              <strong>{ask.question}</strong>
              <Badge tone={ask.relevance === "high" ? "warning" : undefined}>
                {t(`contact.meeting.relevance.${ask.relevance}`)}
              </Badge>
            </div>
            <Claim
              sentence={{ ...ask.basis, evidence: cites[index] ?? [] }}
              onOpenRecord={onOpenRecord}
              onOpenEmail={onOpenEmail}
            />
            <p className="mb-ask-prepare">{ask.prepare}</p>
          </div>
        </PanelRow>
      ))}
    </Panel>
  );
}

// The one watch-out, with what to say, show and not promise. A tinted panel for
// the same reason the sections' risk panel is one: this is the section whose
// FINDING is the bad news, and the tint follows the WRITER first — indigo is
// claimed for every panel of a model-written plan, so a warning tint here would be
// the one card of that plan not saying who wrote it.
//
// It was a `Callout` holding a claim and a FactList, which is content rather
// than something the surface says about itself — a notice's body is prose, and
// a document's section is a panel.
export function TopRisk({
  plan,
  onOpenRecord,
  onOpenEmail,
}: Readonly<{
  plan: MeetingPlan;
  onOpenRecord: OpenRecord;
  onOpenEmail?: OpenEmail;
}>) {
  const t = useT();
  if (!plan.top_risk) {
    return null;
  }
  const { response_plan: response } = plan.top_risk;
  return (
    <Panel
      title={t("contact.meeting.beReady")}
      titleLevel={3}
      tone={plan.generated_by === "model" ? "ai" : "warning"}
    >
      <PanelBody>
        <Claim
          sentence={plan.top_risk.text}
          onOpenRecord={onOpenRecord}
          onOpenEmail={onOpenEmail}
        />
        <FactList
          facts={[
            { key: "say", term: t("contact.meeting.say"), value: response.say },
            {
              key: "show",
              term: t("contact.meeting.show"),
              value: response.show,
            },
            {
              key: "avoid",
              term: t("contact.meeting.avoid"),
              value: response.avoid,
            },
          ]}
        />
      </PanelBody>
    </Panel>
  );
}
