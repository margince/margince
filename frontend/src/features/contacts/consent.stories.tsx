// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import {
  mailPreview,
  NO_ADDRESS_PROBLEM,
} from "../../testing/controllermail.fixtures";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { ConsentSection } from "./consent";

// The Contact 360's Art. 7 proof log + DOI redeem field (G-4/G-5). Three
// purposes cover the ternary state matrix in one render: transactional
// (granted, no DOI), events (unknown, no DOI), marketing_email (unknown,
// requiring double opt-in) — the same PURPOSES/CONSENT shapes
// consent.test.tsx exercises, not invented fixtures.

const PURPOSES = {
  data: [
    {
      id: "p1",
      key: "transactional",
      label: "Deal messages",
      requires_double_opt_in: false,
      created_at: "2026-01-01T00:00:00Z",
    },
    {
      id: "p2",
      key: "events",
      label: "Events",
      requires_double_opt_in: false,
      created_at: "2026-01-01T00:00:00Z",
    },
    {
      id: "p3",
      key: "marketing_email",
      label: "Marketing",
      requires_double_opt_in: true,
      created_at: "2026-01-01T00:00:00Z",
    },
  ],
  page: { next_cursor: null, has_more: false },
};

const CONSENT = {
  state: [
    {
      purpose_id: "p1",
      purpose_key: "transactional",
      state: "granted",
      updated_at: "2026-05-01T10:00:00Z",
    },
    { purpose_id: "p2", purpose_key: "events", state: "unknown" },
    { purpose_id: "p3", purpose_key: "marketing_email", state: "unknown" },
  ],
  events: [
    {
      id: "e1",
      purpose_id: "p1",
      new_state: "granted",
      source: "booking form",
      actor_type: "human",
      actor_id: "u1",
      occurred_at: "2026-05-01T10:00:00Z",
    },
  ],
};

// The write gate reads `writable` off the record itself, so a story that wants
// the Grant/Withdraw/ConfirmDetails verbs must hand the section a writable contact.
const WRITABLE_CONTACT = { writable: true };

function section(routes: RouteMap) {
  return () => {
    installFetchStub(routes);
    return (
      <StoryProviders>
        <ConsentSection contactId="contact-1" contact={WRITABLE_CONTACT} />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof ConsentSection> = {
  title: "Records/Contact 360/Consent section",
  component: ConsentSection,
};
export default meta;

type Story = StoryObj<typeof ConsentSection>;

// ConsentSection always mounts ConfirmDetailsAction underneath the rows
// (P-8/P-9), and that control's useCanWrite("contact", "update") call reaches
// GET /me unconditionally, regardless of which consent state this story is
// about. So every story in this file routes it, granted a full rep seat that
// may write the contact, since none of the states below is itself the story
// about the write gate (ConfirmDetails* below are).
const MAY_WRITE = {
  user: { id: "u1", email: "rep@example.test", full_name: "A Rep" },
  authorization: {
    seat_type: "full",
    objects: { contact: { read: true, update: true } },
  },
  confirm_requests_sendable: true,
};

export const Default: Story = {
  render: section({
    "GET /consent-purposes": () => jsonResponse(PURPOSES),
    "GET /contacts/contact-1/consent": () => jsonResponse(CONSENT),
    "GET /me": () => jsonResponse(MAY_WRITE),
  }),
};

// G-4: the append-only proof log, toggled open on the already-granted row.
export const ProofLogOpen: Story = {
  render: section({
    "GET /consent-purposes": () => jsonResponse(PURPOSES),
    "GET /contacts/contact-1/consent": () => jsonResponse(CONSENT),
    "GET /me": () => jsonResponse(MAY_WRITE),
  }),
  play: async ({ canvasElement }) => {
    // state: the proof log opens only on a press of its toggle.
    const canvas = within(canvasElement);
    const row = (await canvas.findByText("Deal messages")).closest(
      ".consent-row",
    );
    if (!(row instanceof HTMLElement)) {
      throw new Error("consent row not found");
    }
    await userEvent.click(
      within(row).getByRole("button", { name: /proof log/i }),
    );
    await canvas.findByText(/booking form/i);
  },
};

// A workspace that tracks no consent purposes at all — the honest empty
// state, only trusted once the purposes fetch itself has succeeded.
export const Empty: Story = {
  render: section({
    "GET /consent-purposes": () =>
      jsonResponse({ data: [], page: { next_cursor: null, has_more: false } }),
    "GET /contacts/contact-1/consent": () =>
      jsonResponse({ state: [], events: [] }),
    "GET /me": () => jsonResponse(MAY_WRITE),
  }),
};

export const LoadError: Story = {
  render: section({
    "GET /consent-purposes": () => jsonResponse(PURPOSES),
    "GET /contacts/contact-1/consent": () =>
      jsonResponse({ title: "internal error", status: 500 }, 500),
    "GET /me": () => jsonResponse(MAY_WRITE),
  }),
};

// The per-contact ask, under the per-purpose rows. It is a MUTATING control, so
// it is drawn only for a caller who may write the contact — which is why every
// story below states a seat and a grant rather than leaving /me to the default.
const ROWS: RouteMap = {
  "GET /consent-purposes": () => jsonResponse(PURPOSES),
  "GET /contacts/contact-1/consent": () => jsonResponse(CONSENT),
  "GET /contacts/contact-1/consent/mail-preview": () =>
    jsonResponse(mailPreview("record_confirmation")),
};

// The ask opens the mail it would send; the dialog portals, so read the document.
async function openPreview(canvasElement: HTMLElement) {
  const canvas = within(canvasElement);
  await userEvent.click(await canvas.findByTestId("confirm-details-ask"));
  return within(await screen.findByRole("dialog"));
}

async function askAndSend({ canvasElement }: { canvasElement: HTMLElement }) {
  // state: the sent note follows a confirm the reader presses in the preview.
  const dialog = await openPreview(canvasElement);
  await dialog.findByText("Ihre Kontaktdaten prüfen");
  await userEvent.click(
    dialog.getByRole("button", {
      name: englishCopy["controllerMail.confirmSend"],
    }),
  );
  await within(canvasElement).findByTestId("confirm-details-sent");
}

// The link went out. The address is the one the SERVER derived from the
// contact's own record — this surface reports it and cannot choose it.
export const ConfirmDetailsSent: Story = {
  render: section({
    ...ROWS,
    "GET /me": () => jsonResponse(MAY_WRITE),
    "POST /contacts/contact-1/consent/confirm-request": () =>
      jsonResponse(
        {
          delivered_to: "ada@example.test",
          expires_at: "2026-09-13T09:00:00Z",
          queued: true,
        },
        201,
      ),
  }),
  play: askAndSend,
};

// An installation with no outbound relay. The ask is shown with its reason
// rather than hidden. A rep then learns what is missing, instead of hunting
// for an action nobody can see.
export const ConfirmDetailsNoSystemMail: Story = {
  render: section({
    ...ROWS,
    "GET /me": () =>
      jsonResponse({ ...MAY_WRITE, confirm_requests_sendable: false }),
  }),
};

// The token exists and nobody was sent it. The cause is no longer this
// installation's posture, which is refused before a token exists.
export const ConfirmDetailsUndelivered: Story = {
  render: section({
    ...ROWS,
    "GET /me": () => jsonResponse(MAY_WRITE),
    "POST /contacts/contact-1/consent/confirm-request": () =>
      jsonResponse(
        {
          delivered_to: "ada@example.test",
          expires_at: "2026-09-13T09:00:00Z",
          queued: false,
        },
        201,
      ),
  }),
  play: askAndSend,
};

// The mail the ask would send, before the rep sends it.
export const ConfirmDetailsPreview: Story = {
  render: section({ ...ROWS, "GET /me": () => jsonResponse(MAY_WRITE) }),
  play: async ({ canvasElement }) => {
    // state: the mail preview opens only on a press of the ask.
    const dialog = await openPreview(canvasElement);
    await dialog.findByText("Ihre Kontaktdaten prüfen");
  },
};

// A contact with no live address. Refused rather than silently not sent, so a
// rep learns there is no mailbox to ask rather than believing they asked.
export const ConfirmDetailsRefused: Story = {
  render: section({
    ...ROWS,
    "GET /me": () => jsonResponse(MAY_WRITE),
    "GET /contacts/contact-1/consent/mail-preview": () =>
      jsonResponse(NO_ADDRESS_PROBLEM, 422),
  }),
  play: async ({ canvasElement }) => {
    // state: the refusal answers the preview the ask opens.
    const dialog = await openPreview(canvasElement);
    await dialog.findByText(/no live email address/);
  },
};
