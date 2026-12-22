// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ComponentProps } from "react";
import { screen, userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { browserZone } from "../../format/timezone";
import { en as englishCopy } from "../../i18n/en";
import type { Transport } from "../../lib/contacttransports";
import { CONNECTED_ROSTER } from "../../testing/mailroster.testkit";
import {
  allowedPreview,
  previewedAddresses,
} from "../../testing/sendpermission.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { RelinkModal } from "./composerelink";
import { ComposeWindow } from "./composewindow";
import { editSeedOf } from "./schedulededit";

// The composer surface (draftEmail / sendEmail / relinkActivity) rendered off
// the same fixture shapes compose.test.tsx exercises — never a live call. The
// interesting states are reachable only through the form (draft, send-confirm),
// so each story that needs one drives it in `play` with the same userEvent
// steps the unit tests use, keeping the captured frame faithful to a real run.

// The composer's "why are you writing?" dial and the answer these frames give
// it — the same pair compose.test.tsx addresses. Named rather than reached for
// by role alone: To and Cc are comboboxes of their own, so a bare role query
// matches three controls and picks whichever comes first in the document.
//
// It is the WHY that satisfies the send precondition. The consent purposes are
// served below because the composer reads them, but a reader never picks one —
// the answer here is what the send derives its purpose from.
const WHY_ASK = "Reason for contact";
const WHY_ANSWER = "They asked for it";

// One consent purpose is enough to satisfy the Send precondition and populate
// the purpose dropdown; its `label` is what the story clicks and its `key`
// ("transactional") is the wire value a send carries. Mirrors compose.test.tsx's
// PURPOSES, not an invented shape.
const PURPOSES = {
  data: [
    {
      id: "p1",
      key: "transactional",
      label: "Deal messages",
      requires_double_opt_in: false,
      created_at: "2026-01-01T00:00:00Z",
    },
  ],
  page: { next_cursor: null, has_more: false },
};

const DRAFT: components["schemas"]["EmailDraft"] = {
  subject: "Re: Q3 numbers",
  body: "Thanks for the note — following up as promised.",
  to: ["buyer@acme.test"],
  ai_generated: true,
  ai_disclosure: "Drafted with AI assistance. Review before sending.",
  // A voice-styled draft: the profile version is the provenance the banner
  // reports, and the reference is what a send or a discard binds its outcome
  // to. Both are null on a draft no voice profile shaped.
  voice_profile_version: 3,
  draft_ref: "vd-1",
};

// The owner's profile behind that draft, in the middle maturity band — the
// state that adds the provisional label to the disclosure banner.
const VOICE_PROFILE = {
  data: [
    {
      id: "vp-1",
      owner_id: "u1",
      status: "ready",
      maturity: "provisional",
      quality_band: "thin",
      voice_profile_md: "Short sentences. Concrete nouns.",
      profile_version: 3,
      personality_md: "",
      auto_learning_enabled: false,
      active_source_hash: null,
      candidate_version: null,
      last_built_at: null,
      source: "manual",
      captured_by: "human:u1",
      version: 1,
      created_at: "2026-07-01T00:00:00Z",
      updated_at: "2026-07-01T00:00:00Z",
      archived_at: null,
    },
  ],
  page: { next_cursor: null, has_more: false },
};

// Renders the composer over a given route map, always serving the consent
// purposes the purpose selector needs on top of the story's own routes.
function composeStory(
  routes: RouteMap,
  props: Partial<ComponentProps<typeof ComposeWindow>> = {},
) {
  return () => {
    installFetchStub({
      // Every story here renders a control that reads the session. Without
      // this route the stub's list-shaped fallback reads as a malformed one,
      // which fails every grant closed and draws a branch no story is named
      // for.
      "GET /me": meRoute({}),
      "GET /connectors": () => jsonResponse(CONNECTED_ROSTER),
      "GET /consent-purposes": () => jsonResponse(PURPOSES),
      "GET /activities/act-1": () =>
        jsonResponse({
          id: "act-1",
          kind: "email",
          subject: "Q3 numbers",
          occurred_at: "2026-09-01T09:00:00Z",
        }),
      // Send waits on the engine's answer, so each story here starts from
      // an allowed one and its send route decides the refusal.
      "POST /activities/act-1/send-email:preview": (body) =>
        jsonResponse(allowedPreview(previewedAddresses(body))),
      ...routes,
    });
    return (
      <StoryProviders>
        <ComposeWindow
          activityId="act-1"
          entityType="contact"
          entityId="p-1"
          contactId="p-1"
          open
          onClose={() => {}}
          {...props}
        />
      </StoryProviders>
    );
  };
}

// The composer is a Modal portalled to document.body, so a canvas query finds
// an empty div. This waits for the dialog and its To field.
async function composerOnScreen() {
  const dialog = within(await screen.findByRole("dialog"));
  await dialog.findByLabelText("To");
}

// Fills the four Send preconditions (To, subject, body, purpose) then confirms,
// so a story reaches the send outcome (409 gate / 501 unavailable) it captures.
//
// EVERY FIELD BY THE NAME A READER SEES, never by a placeholder: the subject's
// placeholder is the example copy ("Topic of the email") and the body is a
// contentEditable `RichText` that has none at all, so the placeholder queries
// this helper used to make could not match anything the composer draws.
//
// Driven with `storybook/test`'s own userEvent and nothing else. compose.test.tsx
// reaches the same two controls through `writeMessage` and `pickOption`, and both
// import `@testing-library/react` — whose `act` shim is not the one the story
// runner installs, so importing either here replaces a passing story with
// `t.act is not a function`. In a real browser the typing those helpers exist to
// work around is simply what a keystroke does.
//
// `screen` rather than the story canvas throughout: this composer IS a Modal,
// portalled to document.body, so a canvas-scoped query searches an empty div.
async function fillAndSend() {
  await composerOnScreen();
  await userEvent.type(screen.getByLabelText("To"), "buyer@acme.test");
  await userEvent.tab();
  await screen.findByDisplayValue("Re: Q3 numbers");
  await userEvent.clear(screen.getByLabelText("Subject"));
  await userEvent.type(screen.getByLabelText("Subject"), "Following up");
  await userEvent.type(
    screen.getByRole("textbox", { name: "Body" }),
    "As promised.",
  );
  // The dial is a button over a listbox the component portals to the body, so
  // the option is reached OUTSIDE the dialog. One click opens it and one click
  // commits: the trigger TOGGLES, so a second attempt would close the list the
  // first one opened.
  await userEvent.click(screen.getByRole("combobox", { name: WHY_ASK }));
  await userEvent.click(
    await screen.findByRole("option", { name: WHY_ANSWER }),
  );
  await userEvent.click(screen.getByRole("button", { name: "Send" }));
}

const meta: Meta = {
  title: "Patterns/Compose mail/Composer",
};
export default meta;

type Story = StoryObj;

// The composer as it opens: empty fields, the draft bar, and Send disabled
// until the four preconditions are met.
export const Empty: Story = {
  render: composeStory({}),
};

// Drawn in the panel that opened it, as the Worklist drawer does: no window, the
// opener's words on it, and a draft from the start.
export const InAPanel: Story = {
  render: composeStory(
    {
      "GET /voice-profiles": () => jsonResponse(VOICE_PROFILE),
      "POST /activities/act-1/draft-email": () => jsonResponse(DRAFT),
    },
    {
      pane: { title: "Margince draft", send: "Send reply" },
      intent: "Answer the question about the numbers",
      draftOnOpen: true,
    },
  ),
  play: async () => {
    // state: the model's words arrive once the saved draft was read
    await screen.findByText(DRAFT.body);
  },
};

// "Draft with AI" fills To/Subject/Body from the returned EmailDraft and
// discloses it: the AI provenance notice, the voice version that styled it, and
// the provisional label its profile currently carries.
export const Drafted: Story = {
  render: composeStory({
    "GET /voice-profiles": () => jsonResponse(VOICE_PROFILE),
    "POST /activities/act-1/draft-email": () => jsonResponse(DRAFT),
  }),
  play: async () => {
    // state: the draft is written only once the reader presses Draft reply
    await userEvent.click(
      await screen.findByRole("button", { name: "Draft reply" }),
    );
    await screen.findByText(DRAFT.body);
  },
};

// A logged call is context for a new email, never a message to answer.
export const AboutACall: Story = {
  render: composeStory({
    "GET /activities/act-1": () =>
      jsonResponse({
        id: "act-1",
        kind: "call",
        subject: "Voicemail",
        occurred_at: "2026-09-01T09:00:00Z",
      }),
  }),
};

// The thread arrived in a COLLEAGUE's mailbox. The reply still goes out from
// the reader's own, under their own name, so the composer says whose
// conversation this is before they commit to answering it.
//
// A plain info callout rather than the violet band: the band claims machine
// provenance, and this is one contact's mail landing in another's screen.
export const ColleaguesMailbox: Story = {
  render: composeStory({
    "GET /users": () =>
      jsonResponse({
        data: [
          {
            id: "00000000-0000-4000-8000-0000000000c1",
            display_name: "Charlotte Weber",
            email: "charlotte@demo.test",
          },
        ],
        page: { next_cursor: null, has_more: false },
      }),
    "GET /activities/act-1/reply-recipient": () =>
      jsonResponse({
        full_name: "Accounts Singapore",
        first_name: "Accounts",
        address: "accounts.singapore@vendor.test",
        // Not the story viewer, who is …0001 — which is the whole point: a
        // thread the reader's own mailbox took is not somebody else's.
        mailbox_user_ids: ["00000000-0000-4000-8000-0000000000c1"],
      }),
  }),
};

// The review a refused send names, as GET /communication-reviews/{id} serves it.
function reviewOf(
  id: string,
  refusals: components["schemas"]["CommunicationReview"]["refusals"],
) {
  return jsonResponse({
    id,
    state: "needs_context",
    reason_code: refusals[0]?.reason_code ?? "no_compatible_evidence",
    refusals,
  });
}

// A filled, confirmed send comes back 409 consent_not_granted. The modal stays
// open, and the send status shows the engine's reason for the refused address
// with the action the server offers this rep.
export const ConsentBlocked: Story = {
  render: composeStory({
    "GET /communication-reviews/01a0aaaa-bbbb-7ccc-8ddd-eeeeffff0001": () =>
      reviewOf("01a0aaaa-bbbb-7ccc-8ddd-eeeeffff0001", [
        {
          address: "buyer@acme.test",
          reason_code: "no_marketing_consent",
          category: "marketing",
        },
      ]),
    "POST /activities/act-1/send-email": () =>
      jsonResponse(
        {
          code: "consent_not_granted",
          title: "Conflict",
          detail: "suppressed",
          // WHAT THE SERVER ACTUALLY ANSWERS. Without the details this story
          // showed only the explanation, and the action beside it — the whole
          // point of the refusal now — was never rendered in Storybook.
          details: {
            review_id: "01a0aaaa-bbbb-7ccc-8ddd-eeeeffff0001",
            available_actions: ["direct_send"],
            refusals: [
              {
                address: "buyer@acme.test",
                reason_code: "no_marketing_consent",
                category: "marketing",
              },
            ],
          },
        },
        409,
      ),
  }),
  play: async () => {
    // state: the refusal answers a filled and confirmed send
    await fillAndSend();
    await screen.findByText(
      englishCopy["compose.sendAnyway.finding.noPermission"].replace(
        "{address}",
        "buyer@acme.test",
      ),
    );
  },
};

// A SERVER NEWER THAN THIS CLIENT names an action whose label this build does
// not have. The action is dropped rather than rendered as a raw wire enum — and
// what the rep keeps is the reference, which is the whole reason dropping it is
// safe. Without this story that fallback was never looked at.
export const ConsentBlockedUnknownAction: Story = {
  render: composeStory({
    "GET /communication-reviews/01a0aaaa-bbbb-7ccc-8ddd-eeeeffff0002": () =>
      reviewOf("01a0aaaa-bbbb-7ccc-8ddd-eeeeffff0002", []),
    "POST /activities/act-1/send-email": () =>
      jsonResponse(
        {
          code: "consent_not_granted",
          title: "Conflict",
          detail: "suppressed",
          details: {
            review_id: "01a0aaaa-bbbb-7ccc-8ddd-eeeeffff0002",
            available_actions: ["send_anyway_somehow"],
          },
        },
        409,
      ),
  }),
  play: async () => {
    // state: the refusal answers a filled and confirmed send
    await fillAndSend();
    await screen.findByText(englishCopy["compose.sendAnyway.editOnly"]);
  },
};

// No mailbox here can send (422, its code at the top level and no field).
// The refusal names the fix and links to the connect surface.
export const MailboxNotSendCapable: Story = {
  render: composeStory({
    "POST /activities/act-1/send-email": () =>
      jsonResponse(
        {
          type: "https://errors.gradion.com/mailbox_not_send_capable",
          title: "Unprocessable Entity",
          status: 422,
          code: "mailbox_not_send_capable",
          detail: "reconnect your mailbox to enable sending",
        },
        422,
      ),
  }),
  play: async () => {
    // state: the refusal answers a filled and confirmed send
    await fillAndSend();
    await screen.findByRole("link", {
      name: englishCopy["compose.mailboxNotSendCapableGoto"],
    });
  },
};

// No mailer configured: the send answers 501, surfaced as an honest inline
// "Sending is unavailable" note, never thrown into the error channel.
export const SendUnavailable: Story = {
  render: composeStory({
    "POST /activities/act-1/send-email": () =>
      jsonResponse(
        { title: "Not Implemented", detail: "mailer not wired" },
        501,
      ),
  }),
  play: async () => {
    // state: the note answers a filled and confirmed send
    await fillAndSend();
    await screen.findByText(englishCopy["compose.sendUnavailable"]);
  },
};

// The channel reply, over the conversation it answers. A channel send carries
// only the words and the consent purpose, so the server files the reply under
// the conversation's own links — which is why this composer STATES its filing
// where the mail one above offers a picker.
function channelReplyStory(conversation: RouteMap[string], extra?: RouteMap) {
  return () => {
    installFetchStub({
      ...extra,
      "GET /me": meRoute({}),
      "GET /consent-purposes": () => jsonResponse(PURPOSES),
      "GET /activities/act-1": conversation,
      "GET /projects/proj-1": () =>
        jsonResponse({ id: "proj-1", name: "ERP rollout", key: "ERP-27" }),
    });
    return (
      <StoryProviders>
        <ComposeWindow
          activityId="act-1"
          entityType="contact"
          entityId="p-1"
          contactId="p-1"
          kind="message"
          open
          onClose={() => {}}
        />
      </StoryProviders>
    );
  };
}

const CHANNEL_CONVERSATION = {
  id: "act-1",
  kind: "message",
  channel_provider: "telegram",
  subject: null,
};

// The filed conversation: the reply says where it lands, and offers no choice
// about it — nothing on the wire could carry one.
export const ChannelReplyFiled: Story = {
  render: channelReplyStory(() =>
    jsonResponse({
      ...CHANNEL_CONVERSATION,
      links: [
        { entity_type: "contact", entity_id: "p-1" },
        { entity_type: "project", entity_id: "proj-1" },
      ],
    }),
  ),
};

// The unfiled conversation: no project to name, so the line stays away rather
// than announcing a filing that is not happening.
export const ChannelReplyUnfiled: Story = {
  render: channelReplyStory(() =>
    jsonResponse({ ...CHANNEL_CONVERSATION, links: [] }),
  ),
};

// WhatsApp carries no files on a reply, so the composer offers no Attach.
export const ChannelReplyTextOnly: Story = {
  render: channelReplyStory(
    () =>
      jsonResponse({
        ...CHANNEL_CONVERSATION,
        channel_provider: "whatsapp",
        links: [],
      }),
    {
      "GET /channel-providers": () =>
        jsonResponse({
          data: [
            {
              provider: "whatsapp",
              label: "WhatsApp",
              credential_model: "workspace_bot",
              supplies_transport: true,
              attachments: {
                carries: false,
                max_files: 0,
                max_bytes_per_file: 0,
                max_total_bytes: 0,
                max_body_with_files: 0,
              },
            },
          ],
        }),
    },
  ),
};

const TELEGRAM_TAKES_FILES = {
  "GET /channel-providers": () =>
    jsonResponse({
      data: [
        {
          provider: "telegram",
          label: "Telegram",
          credential_model: "workspace_bot",
          supplies_transport: true,
          attachments: {
            carries: true,
            max_files: 10,
            max_bytes_per_file: 20_000_000,
            max_total_bytes: 50_000_000,
            max_body_with_files: 1024,
          },
        },
      ],
    }),
};

// Until the channel list answers, the reply offers no Attach and no reason
// warning: it does not yet know what the channel carries.
export const ChannelReplyWhileListLoads: Story = {
  render: channelReplyStory(
    () =>
      jsonResponse({
        ...CHANNEL_CONVERSATION,
        channel_provider: "whatsapp",
        links: [],
      }),
    { "GET /channel-providers": () => new Promise<Response>(() => {}) },
  ),
};

// Telegram carries files, so once the list says so the reply offers Attach.
export const ChannelReplyTakesFiles: Story = {
  render: channelReplyStory(
    () => jsonResponse({ ...CHANNEL_CONVERSATION, links: [] }),
    TELEGRAM_TAKES_FILES,
  ),
};

// The relink dialog: a cross-object /search returns a few candidates that the
// RecordPicker lists once the user types a query.
export const Default: Story = {
  render: () => {
    installFetchStub({
      "GET /search": () =>
        jsonResponse({
          data: [
            { type: "deal", id: "d-9", title: "Acme renewal" },
            { type: "company", id: "o-2", title: "Acme GmbH" },
            { type: "contact", id: "pp-1", title: "Jane Doe" },
          ],
          page: { has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <RelinkModal
          activityId="act-1"
          entityType="contact"
          entityId="p-1"
          open
          onClose={() => {}}
        />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the candidates list only once the reader types a query
    const dialog = within(await screen.findByRole("dialog"));
    await userEvent.type(dialog.getByRole("searchbox"), "Acme");
    await dialog.findByRole("button", { name: "Acme renewal" });
  },
};

// --- The head, and the two things a rep could not reach from here before -----

// A contact with a second address and paper on file, so the recipient offer and
// the attachment shelf both have something real to draw. Everything the head
// reads comes off these two — the 360 the drawer already holds, and the
// record's own library.
const CONTACT_360 = {
  as_of: "2026-08-15T09:00:00Z",
  contact: {
    id: "p-1",
    full_name: "Dana Brandt",
    emails: [
      { email: "dana@brandt.example", is_primary: true },
      { email: "d.brandt@nordwand.example", is_primary: false },
    ],
  },
  sections_omitted: [],
};

const RECORD_FILES = {
  data: [
    {
      id: "att-1",
      entity_type: "contact",
      entity_id: "p-1",
      filename: "Offer_Nordwand_v3.pdf",
      byte_size: 412_000,
    },
    {
      id: "att-2",
      entity_type: "contact",
      entity_id: "p-1",
      filename: "Site_survey.jpg",
      byte_size: 2_100_000,
    },
    {
      id: "att-3",
      entity_type: "contact",
      entity_id: "p-1",
      filename: "Retrofit_timeline.xlsx",
      byte_size: 88_000,
    },
  ],
  page: { has_more: false },
};

const HEAD_ROUTES: RouteMap = {
  "GET /me": meRoute({}),
  "GET /consent-purposes": () => jsonResponse(PURPOSES),
  "GET /contacts/p-1/360": () => jsonResponse(CONTACT_360),
  "GET /attachments": () => jsonResponse(RECORD_FILES),
};

// An account-started mail from a contact page: the head as a rep meets it.
function headStory(transports?: readonly Transport[], extra: RouteMap = {}) {
  return () => {
    installFetchStub({ ...HEAD_ROUTES, ...extra });
    return (
      <StoryProviders>
        <ComposeWindow
          entityType="contact"
          entityId="p-1"
          contactId="p-1"
          recordAddress="dana@brandt.example"
          transports={transports}
          open
          onClose={() => {}}
        />
      </StoryProviders>
    );
  };
}

/**
 * The head at rest: label beside field in one column a reader sweeps down, Cc
 * standing, Bcc still a button, and — under the body, where a mail client puts
 * it — the attachment shelf, drawn on every mail whether or not anything is
 * attached.
 *
 * What to look at: the value column's right edge is ONE margin with or without
 * a trailing control, and the To line's label sits on the field's own line
 * rather than drifting to the top of a box that grows.
 */
export const Head: Story = {
  render: headStory(),
};

/**
 * The recipient offer. A reader remembers a colleague's NAME and not their
 * address, so the contact is the label and the address is the value — and the
 * one already standing in the To line is not offered back.
 */
export const RecipientOffer: Story = {
  render: headStory(),
  play: async () => {
    // state: the offer opens when the reader focuses To
    await userEvent.click(await screen.findByLabelText("To"));
    await screen.findByText("d.brandt@nordwand.example");
  },
};

/** The copies, once asked for: Cc and Bcc open under To, with what "blind"
 *  means beside the field that does it. They never close again — a field
 *  holding a value may not be hidden. */
export const BlindCopy: Story = {
  render: headStory(),
  play: async () => {
    // state: Cc and Bcc open when the reader asks for them
    await userEvent.click(
      await screen.findByRole("button", { name: "Cc and Bcc" }),
    );
    await screen.findByLabelText("Bcc");
  },
};

/** The paperclip: the record's own paper first, an upload under it. That order
 *  on purpose — the file a rep means is usually already on the record, and a
 *  dropzone at the top would have them upload a second copy of it. */
export const Attaching: Story = {
  render: headStory(),
  play: async () => {
    // state: the shelf of the record's files opens when the reader presses Attach
    await userEvent.click(
      await screen.findByRole("button", { name: /Attach/ }),
    );
    await screen.findByRole("button", { name: /^Offer_Nordwand_v3\.pdf/ });
  },
};

/** Two files chosen: the shelf names each one with its size, and each carries
 *  the control that takes it back off before the send. */
export const Attached: Story = {
  render: headStory(),
  play: async () => {
    // state: two files are chosen from the shelf the reader opens
    await userEvent.click(
      await screen.findByRole("button", { name: /Attach/ }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: /^Offer_Nordwand_v3\.pdf/ }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: /^Retrofit_timeline\.xlsx/ }),
    );
    await screen.findByRole("button", {
      name: /^Remove Retrofit_timeline\.xlsx/,
    });
  },
};

/**
 * The transport dial, on a contact reachable both by mail and on a chat
 * channel. It is drawn only where there IS a choice — one transport is not a
 * decision — and it sits above the fields it governs, because changing it
 * changes what the head even is.
 */
export const TransportChoice: Story = {
  render: headStory([
    { id: "email", label: "Email" },
    { id: "dispact", label: "Dispact", anchorId: "act-chat" },
  ]),
};

/** The head in dark, where every value re-resolves. */
export const HeadDark: Story = {
  globals: { theme: "dark" },
  render: headStory(),
};

// Built through the edit's own seeding, from a message frozen with markup, two
// files and a voice draft, due tomorrow.
const SCHEDULED_EDIT = editSeedOf({
  id: "019f7e65-fbf7-7114-b114-40af4af63ae8",
  status: "scheduled",
  scheduled_at: new Date(Date.now() + 86_400_000).toISOString(),
  scheduled_tz: browserZone(),
  subject: "The renewal quote",
  to: ["dana@brandt.example"],
  body: "Hi Dana, here is the renewal quote. The terms are on the site.",
  html_body:
    '<p>Hi Dana, here is the <strong>renewal quote</strong>. The terms are on <a href="https://nordwand.example/terms">the site</a>.</p>',
  attachments: [
    {
      id: "att-1",
      filename: "Offer_Nordwand_v3.pdf",
      content_type: "application/pdf",
      byte_size: 412_000,
    },
    {
      id: "att-3",
      filename: "Retrofit_timeline.xlsx",
      content_type: "application/vnd.ms-excel",
      byte_size: 88_000,
    },
  ],
  draft_ref: "vd-1",
  links: [{ entity_type: "contact", entity_id: "p-1" }],
  version: 1,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
});

/** A scheduled message opened to be written again: its formatting, its files
 *  and its moment come back as they were scheduled. */
export const EditingScheduled: Story = {
  render: () => {
    installFetchStub(HEAD_ROUTES);
    return (
      <StoryProviders>
        <ComposeWindow
          edit={SCHEDULED_EDIT}
          entityType="contact"
          entityId="p-1"
          open
          onClose={() => {}}
        />
      </StoryProviders>
    );
  },
};

export const EditingScheduledPhone: Story = {
  ...EditingScheduled,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

const SELECTED_REQUEST = {
  id: "act-1",
  kind: "email",
  subject: "Product materials",
  body: "Could you send the brochure and approved product images?",
  direction: "inbound",
  thread_key: "<materials@example.test>",
  occurred_at: "2026-09-01T09:00:00Z",
};

export const SelectedOlderMessage: Story = {
  render: composeStory({
    "GET /activities/act-1": () => jsonResponse(SELECTED_REQUEST),
    "GET /activities": () =>
      jsonResponse({
        data: [
          {
            ...SELECTED_REQUEST,
            id: "act-new",
            subject: "Invoice",
            body: "Later invoice discussion",
            occurred_at: "2026-09-12T09:00:00Z",
          },
          SELECTED_REQUEST,
        ],
        page: { has_more: false },
      }),
  }),
};

export const SelectedOlderMessageDark: Story = {
  ...SelectedOlderMessage,
  globals: { theme: "dark" },
};

export const ColleagueFollowUp: Story = {
  render: composeStory({
    "GET /activities/act-1": () =>
      jsonResponse({
        ...SELECTED_REQUEST,
        voice: {
          author: {
            kind: "colleague",
            display_name: "Mira Voss",
            is_reader: false,
          },
        },
      }),
  }),
};
export const ColleagueFollowUpDark: Story = {
  ...ColleagueFollowUp,
  globals: { theme: "dark" },
};
