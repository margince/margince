import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { Button } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { ContactResearchDrawer } from "./contactdrawers";
import "./contact360.css";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";

// The research drawer's own gallery. The tab gallery lives in
// contactresearch.stories.tsx; this is the WIDE drawer a rep works inside — the
// ready state where a public-source run has staged prose claims, and each is
// mapped onto a profile field before it can be saved.

const meta: Meta<typeof ContactResearchDrawer> = {
  title: "Records/Contact 360/Research drawer",
  component: ContactResearchDrawer,
  parameters: { layout: "fullscreen" },
};
export default meta;

type Story = StoryObj<typeof ContactResearchDrawer>;

// One claim whose source a reader can cite (an http link with a verbatim
// quote), and one whose crawl returned no citable source — the second shows the
// row a reader must supply evidence for before it can be saved.
const readyRun = {
  contact_id: "p-1",
  state: "ready",
  provider_name: "Clearbit",
  generated_at: "2026-08-18T09:00:00Z",
  sources_read: 4,
  claims: [
    {
      ordinal: 1,
      body: "Head of Procurement at Brandt Automotive GmbH.",
      confidence: "high",
      sources: [
        {
          label: "Brandt team page",
          url: "https://brandt-automotive.example/team",
          quote: "Dana Buyer, Head of Procurement",
        },
      ],
    },
    {
      ordinal: 2,
      body: "Speaking at the Berlin fleet-electrification summit in November.",
      confidence: "medium",
      sources: [{ label: "Conference agenda", url: "not-a-web-url" }],
    },
  ],
};

// The record the drawer opens OVER, drawn behind it. Two things ride on it:
// the drawer opens at the side so the record stays legible beside it, and
// a story with nothing behind shows the one thing the drawer is for as an
// empty canvas — and the drawer PORTALS out of the story root, so without a
// stage the root is empty and fe-uat reads the render as a failure.
function ContactBehind() {
  return (
    <div className="wrap">
      <Heading size="xlarge">Dana Buyer</Heading>
      <p className="t-body">Head of Procurement · Brandt Automotive GmbH</p>
      <Button variant="ghost">Deep research</Button>
    </div>
  );
}

function drawer() {
  return (
    <StoryProviders>
      <ToastProvider>
        <ContactBehind />
        <ContactResearchDrawer
          contactId="p-1"
          contactName="Dana Buyer"
          open
          onClose={() => undefined}
        />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
}

/** A provider is bound and the run staged claims: each carries its prose, its
 *  sources, and the picker that turns it into a stored profile value. */
export const Ready: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read"] }),
      "POST /contacts/p-1/research": () => jsonResponse(readyRun),
    });
    return drawer();
  },
};

/** A mapped claim opens its value, quote and source, prefilled from the run. */
export const MappingAClaim: Story = {
  render: Ready.render,
  play: async () => {
    // state: the field is mapped from the picker, which no prop presses
    const dialog = await screen.findByRole("dialog");
    const user = userEvent.setup();
    const [picker] = await within(dialog).findAllByRole("combobox", {
      name: englishCopy["contact.research.mapField"],
    });
    if (!picker) throw new Error("the drawer shows no Profile field picker");
    await user.click(picker);
    await user.click(await screen.findByRole("option", { name: "Role" }));
    await waitFor(() => expect(screen.queryByRole("listbox")).toBeNull());
  },
};

/** No research provider is connected, so nothing was read — the honest empty
 *  state, distinct from a provider that looked and found nothing. */
export const NotConnected: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read"] }),
      "POST /contacts/p-1/research": () =>
        jsonResponse({
          contact_id: "p-1",
          state: "not_connected",
          generated_at: "2026-08-18T09:00:00Z",
          claims: [],
        }),
    });
    return drawer();
  },
};

/** The run is in flight: a provider was asked and has not yet answered, so the
 *  drawer says it is reading rather than showing an empty result. */
export const Loading: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read"] }),
      // A request that never settles holds the query in its loading state.
      "POST /contacts/p-1/research": () => new Promise<Response>(() => {}),
    });
    return drawer();
  },
};

// A long run: enough staged claims, some with long bodies, that the drawer body
// must scroll under a pinned head and foot. This is the overflow case — the
// footer's Save must stay reachable however many claims a run returns.
const longClaims = Array.from({ length: 9 }, (_, index) => ({
  ordinal: index + 1,
  body:
    index % 3 === 0
      ? "Leads the procurement function across the DACH region, with sign-off on fleet contracts above six figures and a seat on the sustainability steering group that sets the electrification targets."
      : `Cited fact ${index + 1} about the contact, read from a public source.`,
  confidence: index % 2 === 0 ? "high" : "medium",
  sources: [
    {
      label: `Source ${index + 1}`,
      url: `https://example.com/source-${index + 1}`,
      quote: `Verbatim passage ${index + 1} the claim was read from.`,
    },
  ],
}));

/** Many staged claims, some long: the body scrolls under a pinned head and foot
 *  so the Save action never leaves the viewport. */
export const ManyClaims: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read"] }),
      "POST /contacts/p-1/research": () =>
        jsonResponse({
          contact_id: "p-1",
          state: "ready",
          provider_name: "Clearbit",
          generated_at: "2026-08-18T09:00:00Z",
          sources_read: 12,
          claims: longClaims,
        }),
    });
    return drawer();
  },
};
