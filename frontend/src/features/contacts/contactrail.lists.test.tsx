/** @vitest-environment happy-dom */
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { view } from "../../testing/contactpage.testkit";
import { listsMe, shortlist } from "../../testing/lists.fixtures";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactRail } from "./contactrail";

afterEach(cleanup);

describe("the Lists group", () => {
  let listsRead = false;
  function serve(me: () => Response, onLists: readonly unknown[] = []) {
    listsRead = false;
    installFetchStub({
      "GET /me": me,
      [`GET /records/contact/${view.contact.id}/lists`]: () => {
        listsRead = true;
        return jsonResponse({ data: onLists });
      },
    });
    render(
      <StoryProviders>
        <ContactRail
          view={view}
          consent={{
            guard: undefined,
            loading: false,
            failed: false,
          }}
          writeRefusalId="write-refused"
        />
      </StoryProviders>,
    );
  }

  const group = async () =>
    within(
      await screen.findByRole("region", { name: en["lists.record.title"] }),
    );

  // Adding to a list is a verb of the contact's More menu, so a contact on no
  // list draws no group at all.
  it("draws no Lists group while the contact is on none", async () => {
    serve(listsMe(true));
    await waitFor(() => expect(listsRead).toBe(true));
    await screen.findByRole("heading", { name: en["record.reach.label"] });
    expect(
      screen.queryByRole("region", { name: en["lists.record.title"] }),
    ).toBeNull();
  });

  it("names each list it is on, with no Add to Shortlist beside them", async () => {
    serve(listsMe(true), [shortlist]);
    const lists = await group();
    expect(
      await lists.findByRole("button", { name: shortlist.name }),
    ).toBeTruthy();
    expect(
      lists.queryByRole("button", { name: en["lists.addToShortlist"] }),
    ).toBeNull();
  });
});
