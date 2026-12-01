// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import type { FilterVocabulary } from "../../lib/filterdata";
import { listsMe } from "../../testing/lists.fixtures";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { OpenedViewPage } from "./filterview";

// `#/filters/<tab>/<viewId>`: a saved view opened to be read first, its
// filter as one sentence above what it selects, and edited in place.
const meta: Meta<typeof OpenedViewPage> = {
  title: "Patterns/Filters and views/Opened view",
  component: OpenedViewPage,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof OpenedViewPage>;
type Canvas = ReturnType<typeof within>;

const VIEW_ID = "01a0f000-0000-7000-8000-0000000000a1";

const VOCABULARY: FilterVocabulary = {
  resource: "contact",
  fields: [
    {
      name: "city",
      type: "text",
      operators: ["eq", "neq", "contains"],
      custom: false,
    },
    {
      name: "last_activity_at",
      type: "date",
      operators: ["gt", "lt"],
      custom: false,
    },
  ],
};

const VIEW = {
  id: VIEW_ID,
  owner_id: "00000000-0000-4000-8000-000000000001",
  resource: "contacts",
  name: "Berlin contacts, quiet 45 days",
  query: {
    filter: {
      and: [
        { field: "city", op: "eq", value: "Berlin" },
        { field: "last_activity_at", op: "lt", value: { days_ago: 45 } },
      ],
    },
  },
  version: 3,
};

const ROWS = Array.from({ length: 25 }, (_, index) => ({
  id: `p-${index}`,
  full_name: `Contact ${index + 1}`,
  city: "Berlin",
  last_activity_at: "2026-07-01",
}));

const problem = (status: number, code: string, detail: string) =>
  jsonResponse({ title: "Refused", status, code, detail }, status);

type Answer =
  | "view"
  | "held"
  | "gone"
  | "failed"
  | "fieldsFailed"
  | "conflict"
  | "readSeat";

function routes(answer: Answer = "view") {
  installFetchStub({
    "GET /me": listsMe(true),
    [`GET /views/${VIEW_ID}`]: () => {
      if (answer === "held") {
        return new Promise<Response>(() => undefined);
      }
      if (answer === "failed") {
        return problem(
          503,
          "service_unavailable",
          "The server is not answering.",
        );
      }
      return answer === "gone"
        ? problem(404, "not_found", "Not found.")
        : jsonResponse(VIEW);
    },
    [`PATCH /views/${VIEW_ID}`]: () =>
      answer === "conflict"
        ? problem(409, "version_skew", "The view changed since it was read.")
        : jsonResponse({ ...VIEW, version: 4 }),
    "GET /filters/vocabulary": () =>
      answer === "fieldsFailed"
        ? problem(503, "service_unavailable", "The server is not answering.")
        : jsonResponse(VOCABULARY),
    "POST /filters/preview": () =>
      answer === "readSeat"
        ? problem(403, "seat_tier_insufficient", "seat tier insufficient")
        : jsonResponse({
            resource: "contact",
            match_count: 214,
            columns: ["id", "full_name", "city", "last_activity_at"],
            rows: ROWS,
            truncated: true,
          }),
  });
}

function opened(answer?: Answer) {
  return () => {
    routes(answer);
    return <OpenedViewPage tab="contacts" viewId={VIEW_ID} />;
  };
}

/** Edit conditions, then the city changed: the view no longer says what it saved. */
async function changeCity(canvas: Canvas) {
  await userEvent.click(
    await canvas.findByRole("button", { name: en["filters.editConditions"] }),
  );
  const city = canvas.getByDisplayValue("Berlin");
  await userEvent.clear(city);
  await userEvent.type(city, "Hamburg");
}

// Until the view and the fields that name its sentence are read, the page
// waits under the name the trail gives it, never as an empty builder.
export const Loading: Story = { render: opened("held") };

// Results first: the filter as one sentence, what it selects open beneath it,
// and nothing in the accent, because there is nothing yet to keep.
export const Reading: Story = { render: opened() };

// The rows open where the sentence was; with nothing changed, Done folds them.
export const EditingUnchanged: Story = {
  render: opened(),
  play: async ({ canvasElement }) => {
    // state: the rows open only on a press of Edit conditions.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: en["filters.editConditions"] }),
    );
    await canvas.findByRole("button", { name: en["filters.done"] });
  },
};

// Changed: discard, keep it as a new view, or save it back over this one.
export const EditingChanged: Story = {
  render: opened(),
  play: async ({ canvasElement }) => {
    // state: the unsaved notice follows an edit the reader types.
    const canvas = within(canvasElement);
    await changeCity(canvas);
    await canvas.findByText(en["filters.unsavedChanges"]);
  },
};

// Somebody changed the view since it was opened: the save is refused, and the
// way to see their change is beside the refusal.
export const VersionConflict: Story = {
  render: opened("conflict"),
  play: async ({ canvasElement }) => {
    // state: the conflict is the server's answer to a save.
    const canvas = within(canvasElement);
    await changeCity(canvas);
    await userEvent.click(
      canvas.getByRole("button", { name: en["filters.saveChanges"] }),
    );
    await canvas.findByText(en["filters.view.conflict"]);
  },
};

// Deleted, or never there: one heading, one sentence, the way back.
export const Gone: Story = { render: opened("gone") };

// A read that failed is not a view that is gone: why, and the read again.
export const ReadFailed: Story = {
  render: opened("failed"),
  play: async ({ canvasElement }) => {
    // state: a failed view read is the server's answer on load.
    await within(canvasElement).findByRole("button", { name: "Reload view" });
  },
};

// The fields that word its sentence could not be read: under the view's name,
// why, and the read again, rather than a sentence that only counts.
export const FieldsFailed: Story = {
  render: opened("fieldsFailed"),
  play: async ({ canvasElement }) => {
    // state: a failed fields read is the server's answer on load.
    await within(canvasElement).findByRole("button", { name: "Retry" });
  },
};

// The view's own verbs, behind the More at the end of its name's row.
export const MoreOpen: Story = {
  render: opened(),
  play: async ({ canvasElement }) => {
    // state: the menu opens only on a press of its trigger.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: en["filters.library.rowMore"].replace("{name}", VIEW.name),
      }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("button", {
      name: "Delete view",
    });
  },
};

// A read seat opens its view and is refused the count: the count says so, and
// the reason sits in the results.
export const ReadSeat: Story = {
  render: opened("readSeat"),
  play: async ({ canvasElement }) => {
    // state: the refusal is the server's answer on load.
    await within(canvasElement).findByRole("alert");
  },
};

// Dark, reading and changed: the sentence, the rows beneath it, and the foot
// offering a save, each drawn in mixes the dark theme re-derives.
export const ReadingDark: Story = { ...Reading, globals: { theme: "dark" } };

export const EditingChangedDark: Story = {
  ...EditingChanged,
  globals: { theme: "dark" },
};
