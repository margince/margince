import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { FailedMediaNote } from "./connectors.businessmedia";

const meta: Meta<typeof FailedMediaNote> = {
  title: "Settings/Data/Integrations/Failed media note",
  component: FailedMediaNote,
};
export default meta;
type Story = StoryObj<typeof FailedMediaNote>;

const MESSAGE = "018f3a1b-0000-7000-8000-0000000000a1";
const CONTACT = "018f3a1b-0000-7000-8000-0000000000c1";
const SENTENCE =
  "Since 30/10/2026, 08:00, 2 files in customers’ messages could not be downloaded. Their messages were filed without them.";

// The latest message is filed on a contact the reader may open.
export const LinksTheLatestMessage: Story = {
  render: () => {
    stubWithSession(
      {
        [`GET /activities/${MESSAGE}`]: () =>
          jsonResponse({
            id: MESSAGE,
            links: [{ entity_type: "contact", entity_id: CONTACT }],
          }),
        "GET /records/references": () =>
          jsonResponse({
            data: [{ id: CONTACT, name: "Linh Tran", archived: false }],
          }),
      },
      { channel_connection: ["read"], contact: ["read"] },
    );
    return (
      <StoryProviders>
        <FailedMediaNote sentence={SENTENCE} latest={MESSAGE} />
      </StoryProviders>
    );
  },
};

// The reader may not read the message, so the count stands alone.
export const MessageNotReadable: Story = {
  render: () => {
    stubWithSession(
      {
        [`GET /activities/${MESSAGE}`]: () =>
          jsonResponse({ status: 404, code: "not_found" }, 404),
      },
      { channel_connection: ["read"] },
    );
    return (
      <StoryProviders>
        <FailedMediaNote sentence={SENTENCE} latest={MESSAGE} />
      </StoryProviders>
    );
  },
};
