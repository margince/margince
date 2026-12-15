import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { ReaderRendering, TranslateToggle } from "./readerrendering";
import { TimelineText } from "./timelinetext";

const ACTIVITY = "11111111-1111-4111-8111-111111111111";
const ROUTE = `POST /activities/${ACTIVITY}/reader-rendering`;
const ORIGINAL =
  "Wir haben über die Verlängerung gesprochen. Sie möchten das Angebot bis Freitag sehen.";
const LONG =
  "Wir haben über die Verlängerung gesprochen. Sie möchten das Angebot bis Freitag sehen, mit den Preisen für das zweite Lager und einem Plan für die ersten zwei Wochen nach dem Go-live. Herr Hoa fragt, wer das Risiko trägt, wenn der Termin rutscht, und möchte die Antwort schriftlich.";
const RENDERED = {
  activity_id: ACTIVITY,
  source_language: "de",
  target_language: "en",
  body: "We talked about the renewal. They want to see the offer by Friday.",
  unchanged: false,
  model_used: "stub-model",
  generated_at: "2026-11-04T09:00:00Z",
};

const meta = {
  title: "Components/AI and provenance/Reader rendering",
  component: ReaderRendering,
} satisfies Meta<typeof ReaderRendering>;
export default meta;

/** A surface that places the press the way every caller does: after its last word. */
function Note() {
  return (
    <StoryProviders>
      <ReaderRendering activityId={ACTIVITY} language="de">
        {(view) => (
          <p className="t-body">
            {view.body ?? ORIGINAL}
            {view.press && <TranslateToggle {...view.press} />}
          </p>
        )}
      </ReaderRendering>
    </StoryProviders>
  );
}

/** A long note in a narrow timeline column: folded, the press joins Show more. */
function FoldedNote() {
  return (
    <StoryProviders>
      <div style={{ maxInlineSize: 420 }}>
        <ReaderRendering activityId={ACTIVITY} language="de">
          {(view) => (
            <TimelineText
              text={view.body ?? LONG}
              entry={{ kind: "note", transcript: false, subject: null }}
              press={view.press}
            />
          )}
        </ReaderRendering>
      </div>
    </StoryProviders>
  );
}

async function pressTranslate(canvasElement: HTMLElement) {
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: en["readerRendering.show"],
    }),
  );
}

async function seeOriginalShows(canvasElement: HTMLElement) {
  await within(canvasElement).findByRole("button", {
    name: en["readerRendering.showOriginal"],
  });
}

/** A German note read in English: Translate follows its last word. */
export const Translate: StoryObj = {
  render: () => {
    installFetchStub({});
    return <Note />;
  },
};

export const TranslateDark: StoryObj = {
  ...Translate,
  globals: { theme: "dark" },
};

/** While the model writes, the press reads Translating… in the muted ink. */
export const Translating: StoryObj = {
  render: () => {
    installFetchStub({ [ROUTE]: () => new Promise<Response>(() => {}) });
    return <Note />;
  },
  play: async ({ canvasElement }) => {
    // state: the rendering on its way, which only a press on Translate starts
    await pressTranslate(canvasElement);
    await within(canvasElement).findByRole("button", {
      name: en["readerRendering.pending"],
    });
  },
};

/** The rendering takes the original's place, with the AI mark and See original. */
export const Translated: StoryObj = {
  render: () => {
    installFetchStub({ [ROUTE]: () => jsonResponse(RENDERED) });
    return <Note />;
  },
  play: async ({ canvasElement }) => {
    // state: the rendering in place, which only a press on Translate brings
    await pressTranslate(canvasElement);
    await seeOriginalShows(canvasElement);
  },
};

export const TranslatedDark: StoryObj = {
  ...Translated,
  globals: { theme: "dark" },
};

/** A clamp would cut the press, so a folded text carries it on its Show more line. */
export const Folded: StoryObj = {
  render: () => {
    installFetchStub({});
    return <FoldedNote />;
  },
};

export const FoldedTranslated: StoryObj = {
  render: () => {
    installFetchStub({
      [ROUTE]: () =>
        jsonResponse({
          ...RENDERED,
          body: "We talked about the renewal. They want to see the offer by Friday, with prices for the second warehouse and a plan for the first two weeks after go-live. Mr Hoa asks who carries the risk if the date slips, and wants the answer in writing.",
        }),
    });
    return <FoldedNote />;
  },
  play: async ({ canvasElement }) => {
    // state: the folded rendering, which only a press on Translate brings
    await pressTranslate(canvasElement);
    await seeOriginalShows(canvasElement);
  },
};

export const FoldedDark: StoryObj = {
  ...FoldedTranslated,
  globals: { theme: "dark" },
};

/** A note whose language was not known turns out to be the reader's already. */
export const AlreadyInYourLanguage: StoryObj = {
  render: () => {
    installFetchStub({
      [ROUTE]: () =>
        jsonResponse({
          activity_id: ACTIVITY,
          target_language: "en",
          body: ORIGINAL,
          unchanged: true,
          generated_at: "2026-11-04T09:00:00Z",
        }),
    });
    return <Note />;
  },
  play: async ({ canvasElement }) => {
    // state: the answer to a press on Translate, which no prop gives
    await pressTranslate(canvasElement);
    await within(canvasElement).findByText(en["readerRendering.alreadyYours"]);
  },
};

/** An installation with no AI model says so, once pressed, under the text. */
export const NoModel: StoryObj = {
  render: () => {
    installFetchStub({
      [ROUTE]: () =>
        jsonResponse(
          { code: "ai_not_configured", status: 409, detail: "no model" },
          409,
        ),
    });
    return <Note />;
  },
  play: async ({ canvasElement }) => {
    // state: the answer to a press on Translate, which no prop gives
    await pressTranslate(canvasElement);
    await within(canvasElement).findByText(en["readerRendering.noModel"]);
  },
};

export const NoModelDark: StoryObj = {
  ...NoModel,
  globals: { theme: "dark" },
};
