// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { AskMarginceModal } from "./corpusask";

// Ask your documents: the one question box in the product whose search is
// BOUNDED, which is what lets it refuse instead of guessing.
//
// So the outcomes get one story each, and they are here rather than folded
// into two because the whole endpoint exists to keep them apart: `not_covered`
// is about the QUESTION and quotes the set's own topic statement back — the
// only thing on screen telling the reader what the set is FOR, read at their
// least patient moment — `not_ready` is about the SET, and
// `retrieval_unavailable` says nothing was searched at all. Drawn as one bare
// "no answer" they would send the reader after the wrong thing, and nothing in
// the render gate would notice.
//
// It is a DIALOG, opened from the command palette over whatever page the
// reader was on, and it holds two columns: the answer on the left and the
// document a citation opens on the right. Both halves are in every frame —
// a story that captured only the answer would say nothing about the half the
// citations exist to reach.
//
// `AskMarginceModal` refuses to ask without `knowledge_corpus:read` and refuses
// when the workspace filed no set, so both are routed in every story: either
// omission draws a dead box under a name that claims an answer.

type Answer = components["schemas"]["KnowledgeAnswer"];
type Corpus = components["schemas"]["KnowledgeCorpus"];

const SET_ID = "00000000-0000-4000-8000-0000000000a1";

const SET: Corpus = {
  id: SET_ID,
  name: "How we operate",
  topic_statement: "How this product is operated, day to day.",
  min_similarity: 0.35,
  default_ask: true,
  shipped: false,
  coverage: {
    documents_total: 12,
    chunks_total: 1_180,
    chunks_embedded: 1_180,
    embed_state: "complete",
  },
  created_at: "2026-08-01T00:00:00Z",
};

// A second set the workspace filed but did not mark: `preferredSet` still opens
// on the marked one, and the picker only exists at all once there are two.
const OTHER_SET: Corpus = {
  ...SET,
  id: "00000000-0000-4000-8000-0000000000a2",
  name: "Pricing and plans",
  topic_statement: "What each plan costs and what it includes.",
  default_ask: false,
};

const DOC_ID = "00000000-0000-4000-8000-0000000000b1";

// The written paragraph, with the marker the model puts at the end of the
// sentence it is citing. `[1]` is what becomes the pressable source.
const ANSWERED: Answer = {
  outcome: "answered",
  generated_by: "model",
  summary: "Captured messages are kept for 400 days. [1]",
  corpus: {
    id: SET_ID,
    name: SET.name,
    topic_statement: SET.topic_statement,
    shipped: false,
  },
  coverage: SET.coverage,
  claims: [
    {
      chunk_id: "00000000-0000-4000-8000-0000000000c1",
      document_id: DOC_ID,
      document_name: "operating.md",
      line: 14,
      column: 3,
      text: "Captured messages are kept for 400 days.",
      quote: "kept for 400 days from the day they arrive",
    },
  ],
};

// The document behind that citation, holding the quote verbatim: the pane
// marks the span where it was written, which is the part that lets a reader
// judge whether the sentence is a fair reading of it.
const DOCUMENT = [
  "# Operating",
  "",
  "## Retention",
  "",
  "Captured messages are kept for 400 days from the day they arrive.",
  "Anything older is purged in the nightly sweep.",
].join("\n");

// A refusal cites nothing, but it is still WRITTEN: the model says in its own
// words what this set holds instead, which is what the reader needs in order to
// know where to go next.
const NOT_COVERED: Answer = {
  ...ANSWERED,
  outcome: "not_covered",
  summary:
    "Nothing in this set priced a plan — it covers how the product is run, day to day.",
  claims: [],
};

// The same refusal with nobody to write it. The set's standing topic statement
// is then the only thing on screen saying what it is for, and it is quoted back
// as the fallback rather than printed beside a sentence.
const NOT_COVERED_UNWRITTEN: Answer = {
  ...NOT_COVERED,
  generated_by: "deterministic",
  summary: undefined,
};

// Mid-ingest: the set is still being read, so the question was never put to the
// whole of it.
const NOT_READY: Answer = {
  ...NOT_COVERED_UNWRITTEN,
  outcome: "not_ready",
  coverage: {
    documents_total: 12,
    chunks_total: 1_180,
    chunks_embedded: 407,
    embed_state: "indexing",
  },
};

const RETRIEVAL_UNAVAILABLE: Answer = {
  ...NOT_COVERED_UNWRITTEN,
  outcome: "retrieval_unavailable",
};

// The nearest passages, carrying no written sentence, because nothing read
// them. This is the one outcome that is neither an answer nor a refusal.
const UNREVIEWED: Answer = {
  ...ANSWERED,
  outcome: "unreviewed",
  generated_by: "deterministic",
  summary: undefined,
  claims: [
    {
      chunk_id: "00000000-0000-4000-8000-0000000000c1",
      document_id: DOC_ID,
      document_name: "operating.md",
      line: 14,
      column: 3,
      quote: "kept for 400 days from the day they arrive",
    },
  ],
};

const ASK_ROUTE = `POST /knowledge/corpora/${SET_ID}/ask`;

function askCard(
  question: string,
  reply: () => Response | Promise<Response>,
  sets: readonly Corpus[] = [SET],
) {
  const routes: RouteMap = {
    "GET /me": meRoute({ knowledge_corpus: ["read"] }),
    "GET /knowledge/corpora": () => jsonResponse({ items: sets }),
    [ASK_ROUTE]: reply,
    // The document pane fetches the file itself rather than JSON about it.
    [`GET /knowledge/documents/${DOC_ID}`]: () => new Response(DOCUMENT),
  };
  return () => {
    installFetchStub(routes);
    // No frame of our own: the dialog portals to the document body and brings
    // its own width, and a wrapper around it would frame nothing.
    return (
      <StoryProviders>
        <AskMarginceModal open carriedQuestion={question} onClose={() => {}} />
      </StoryProviders>
    );
  };
}

// The dialog portals to the document body, so it is NOT inside the story's
// canvas element. A play that queried the canvas would find an empty div and
// time out on every frame — the surface is on the page, just not under the
// story's own root.
function dialog() {
  return within(document.body);
}

// The palette only fills the box, so every outcome presses Ask itself. The set
// is chosen in an effect as the list lands, and a press before that is refused.
async function pressAsk() {
  const submit = await dialog().findByRole("button", { name: "Ask" });
  await waitFor(() => expect(submit).not.toHaveAttribute("disabled"));
  await userEvent.click(submit);
  return submit;
}

function seeAnswer(settled: RegExp) {
  return async () => {
    // state: Ask is pressed once a set is chosen, and the answer arrives
    await pressAsk();
    await dialog().findByText(settled);
  };
}

const meta: Meta<typeof AskMarginceModal> = {
  title: "Records/Ask your documents",
  component: AskMarginceModal,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof AskMarginceModal>;

// The frame and the wait the two answered frames share, NAMED on each rather
// than inherited by one from the other.
//
// A story that picks up its `play` through a spread is indexed WITHOUT the
// `play-fn` tag — the indexer reads the object literal in front of it, not what
// the spread resolves to — and the capture gate keys its settle on that tag. The
// dark frame was therefore screenshotted 250ms after paint rather than 1.5s,
// which on this card is before the answer has arrived.
const answeredCard = askCard("how long are captured messages kept", () =>
  jsonResponse(ANSWERED),
);
const readTheAnswer = seeAnswer(/Captured messages are kept for 400 days/);

// The answer, whole: the written sentence, the indigo badge saying an agent
// wrote it, and the numbered source at the end of the sentence — whose
// accessible name is the document and the line, so the number is never the only
// thing telling a reader where it goes. A dialog that dropped any of them would
// still look like an answer.
export const Answered: Story = {
  render: answeredCard,
  play: readTheAnswer,
};

// The same answer on the dark ground. The AI-assisted badge is the indigo
// provenance mark, whose ground and text are both color-mix() of tokens that
// lift with the dark accent — a badge that reads as a claim about a model in
// light can go illegible here and nothing else in the dialog would.
export const AnsweredDark: Story = {
  render: answeredCard,
  play: readTheAnswer,
  globals: { theme: "dark" },
};

// The refusal that is about the QUESTION: searched in full, nothing close
// enough — and the writer's own sentence saying what the set holds instead,
// because a reader who has just been refused is the reader who most needs to
// know where to go next.
export const NotCovered: Story = {
  render: askCard("what does the Professional plan cost", () =>
    jsonResponse(NOT_COVERED),
  ),
  play: seeAnswer(/covers how the product is run/),
};

// The same refusal with no sentence written. The set's standing topic statement
// is the fallback, and it is the only thing left on screen that says what this
// set is for.
export const NotCoveredUnwritten: Story = {
  render: askCard("what does the Professional plan cost", () =>
    jsonResponse(NOT_COVERED_UNWRITTEN),
  ),
  play: seeAnswer(/How this product is operated, day to day/),
};

// The refusal about the SET: it is still being read, and nothing is wrong with
// the question. Its own plate with its own heading — the same shape the
// not-covered refusal draws, so all three refusals read alike — and its own
// WORDS, because a reader told "not covered" goes looking for a document to
// file when the one they need is already there.
export const NotReady: Story = {
  render: askCard("how long are captured messages kept", () =>
    jsonResponse(NOT_READY),
  ),
  play: seeAnswer(/The question is not the problem/),
};

// The refusal about the INSTALLATION: no search lane is bound, so nothing was
// searched at all. Neither the question nor the set is at fault, and a dialog
// that said either would send the reader after the wrong thing.
export const RetrievalUnavailable: Story = {
  render: askCard("how long are captured messages kept", () =>
    jsonResponse(RETRIEVAL_UNAVAILABLE),
  ),
  play: seeAnswer(/nothing was searched/),
};

// Neither an answer nor a refusal: the search found these passages and nothing
// judged whether they answer the question. The caveat LEADS the answer column,
// because a passage sitting where an answer goes is read as one.
export const Unreviewed: Story = {
  render: askCard("what is the boiling point of nitrogen", () =>
    jsonResponse(UNREVIEWED),
  ),
  play: seeAnswer(/They have not been reviewed/),
};

// Mid-ask: the button keeps its label and says it is busy beside it; swapping
// the word or disabling it would move the reader off what is about to answer.
export const Asking: Story = {
  render: askCard(
    "how long are captured messages kept",
    () => new Promise<Response>(() => {}),
  ),
  play: async () => {
    // state: Ask is pressed, and the answer never arrives
    const submit = await pressAsk();
    await waitFor(() => expect(submit).toHaveAttribute("aria-busy", "true"));
  },
};

// Nothing carried and nothing typed: the head's indigo and its AI-assisted
// badge say who answers here, and the one indigo verb on the surface waits with
// nothing to ask.
// The resting frame and its wait, named on both for the reason given above the
// answered pair: a `play` inherited through a spread loses its `play-fn` tag.
const idleCard = askCard("", () => jsonResponse(ANSWERED));
const askStaysRefused: Story["play"] = async () => {
  // state: Ask stays refused until a question that fits is typed
  const submit = await dialog().findByRole("button", { name: "Ask" });
  await waitFor(() => expect(submit).toHaveAttribute("disabled"));
};

export const Idle: Story = {
  render: idleCard,
  play: askStaysRefused,
};

// The same resting surface on the dark ground. Every indigo on it — the panel's
// border and header band, the badge's fill and text, the button's fill — is a
// color-mix() of tokens that lift with the dark accent, and a head that reads
// as a claim about a model in light can go illegible here.
export const IdleDark: Story = {
  render: idleCard,
  play: askStaysRefused,
  globals: { theme: "dark" },
};

// Typed rather than carried, which is the other half of the surface: the reader
// composes the question and presses the one indigo verb themselves.
export const HandTyped: Story = {
  render: askCard("", () => jsonResponse(ANSWERED)),
  play: async () => {
    // state: the question is typed and Ask is pressed
    const canvas = dialog();
    await userEvent.type(
      await canvas.findByLabelText(englishCopy["corpusAsk.question"]),
      "how long are captured messages kept",
    );
    await pressAsk();
    await canvas.findByText(/Captured messages are kept for 400 days/);
  },
};

// A carried question past the limit. The box keeps it to be shortened, and the
// counter and the refusal sit under it. Ask waits until it fits.
export const CarriedTooLong: Story = {
  render: askCard("How long are captured messages kept? ".repeat(28), () =>
    jsonResponse(ANSWERED),
  ),
  play: askStaysRefused,
};

// Two sets, which is the only condition under which the picker exists — a
// workspace with one is never asked which. It matters that the picker is drawn
// ABOVE the question and pre-chosen: the box is never offered with no set
// selected, so a reader who arrives carrying a question can be answered without
// choosing one first.
export const WhichSet: Story = {
  render: askCard("", () => jsonResponse(ANSWERED), [SET, OTHER_SET]),
};

// The other column, which is what the citations exist to reach: pressing the
// numbered source opens that document beside the answer with the quoted span
// marked where it was written. An answer whose sources cannot be followed is a
// set of claims, and the whole endpoint is built to refuse producing those.
export const CitationOpen: Story = {
  render: answeredCard,
  play: async () => {
    // state: the source is opened from the answer by a press
    await readTheAnswer();
    const canvas = dialog();
    await userEvent.click(
      await canvas.findByRole("button", { name: /operating\.md, line 14/ }),
    );
    await canvas.findByRole("link", { name: "Open file" });
  },
};
