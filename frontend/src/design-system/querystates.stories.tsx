// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import { ProblemError } from "../lib/problem";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { Button, Field, Modal, TextInput } from "./atoms";
import { DrawerBody, DrawerFoot, DrawerHead } from "./drawerbands";
import { Heading } from "./heading";
import { Panel, PanelBody, PanelRow } from "./panel";
import {
  LoadMoreButton,
  QueryGate,
  QueryStates,
  WriteRefused,
} from "./querystates";

// The two surfaces `querystates.tsx` renders for every screen. QueryGate is the
// shared loading/error/empty/loaded ladder a detail read goes through.
// Each state gets one story, driven by a small demo query against the shared
// fetch stub. React-query's result shape isn't meant to be built by hand.
// WriteRefused is the other half: what a screen says when the server refused the write.
// LoadMoreButton is the one "Load more" a paged list ends with.
const meta: Meta = {
  title: "Patterns/Screen plumbing",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function Demo({ empty }: Readonly<{ empty?: boolean }>) {
  const query = useQuery({
    queryKey: ["story-demo"],
    queryFn: async () => {
      // contract-fetch:allow story fixture — /v1/story-demo is no contract operation; the story needs a query that fails without a stack behind it
      const response = await fetch("/v1/story-demo");
      const body = (await response.json()) as { name: string } | null;
      if (!response.ok) {
        throw new Error("request failed");
      }
      return body;
    },
  });
  return (
    <QueryGate
      query={query}
      empty={empty ? () => true : undefined}
      pendingLabel="Loading the section"
    >
      {(data) => <p>{data?.name}</p>}
    </QueryGate>
  );
}

export const Pending: Story = {
  render: () => {
    installFetchStub({
      "GET /story-demo": () => new Promise<Response>(() => undefined),
    });
    return (
      <StoryProviders>
        <Demo />
      </StoryProviders>
    );
  },
};

export const ErrorState: Story = {
  render: () => {
    installFetchStub({
      "GET /story-demo": () =>
        jsonResponse(
          { title: "Forbidden", detail: "missing scope contacts:read" },
          403,
        ),
    });
    return (
      <StoryProviders>
        <Demo />
      </StoryProviders>
    );
  },
};

export const EmptyState: Story = {
  render: () => {
    installFetchStub({
      "GET /story-demo": () => jsonResponse({ name: "unused" }),
    });
    return (
      <StoryProviders>
        <Demo empty />
      </StoryProviders>
    );
  },
};

export const Loaded: Story = {
  render: () => {
    installFetchStub({
      "GET /story-demo": () => jsonResponse({ name: "Anna Weber" }),
    });
    return (
      <StoryProviders>
        <Demo />
      </StoryProviders>
    );
  },
};

/** The next page of a list, offered. */
export const LoadMore: Story = {
  render: () => (
    <StoryProviders>
      <LoadMoreButton
        query={{
          hasNextPage: true,
          isFetchingNextPage: false,
          fetchNextPage: () => undefined,
        }}
      />
    </StoryProviders>
  ),
};

/** `keep`: a read that answered once and then failed to refresh. The failure
 *  is a line over the rows it already drew, so nothing the reader holds closes. */
export const KeptThroughAFailedRefresh: Story = {
  render: () => (
    <StoryProviders>
      <QueryStates
        query={{
          isPending: false,
          isError: true,
          error: new ProblemError({
            status: 503,
            detail: "The server did not answer.",
          }),
          data: { name: "Anna Weber" },
          refetch: () => undefined,
        }}
        pendingLabel="Loading the section"
        keep
      >
        <p>Anna Weber</p>
      </QueryStates>
    </StoryProviders>
  ),
};

/** The same button while that page reads: pending, so it keeps focus, takes
 *  no second press and shows the turning mark. */
export const LoadMoreFetchingNextPage: Story = {
  render: () => (
    <StoryProviders>
      <LoadMoreButton
        query={{
          hasNextPage: true,
          isFetchingNextPage: true,
          fetchNextPage: () => undefined,
        }}
      />
    </StoryProviders>
  ),
};

const AUDITED = Array.from({ length: 24 }, (_, n) => `Change ${n + 1}`);
const FIRST_PAGE = 16;

function PagedChanges() {
  const [all, setAll] = useState(false);
  return (
    <Panel title="Changes">
      {AUDITED.slice(0, all ? undefined : FIRST_PAGE).map((change) => (
        <PanelRow key={change} record>
          {change}
        </PanelRow>
      ))}
      {!all && (
        <PanelBody>
          <LoadMoreButton
            query={{
              hasNextPage: true,
              isFetchingNextPage: false,
              fetchNextPage: () => setAll(true),
            }}
          />
        </PanelBody>
      )}
    </Panel>
  );
}

/** The last page, loaded by key: the button leaves, and focus lands on the
 *  first new row, in the button's old place. The page does not scroll. */
export const LoadMoreLastPage: Story = {
  render: () => (
    <StoryProviders>
      <PagedChanges />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the row that takes focus is in view with no scroll
    const canvas = within(canvasElement);
    const more = canvas.getByRole("button", {
      name: englishCopy["list.loadMore"],
    });
    more.focus();
    const scrolled = globalThis.scrollY;
    await userEvent.keyboard("{Enter}");
    const added = canvas.getByText(`Change ${FIRST_PAGE + 1}`);
    await waitFor(() => expect(added).toHaveFocus());
    expect(globalThis.scrollY).toBe(scrolled);
    const { top, bottom } = added.getBoundingClientRect();
    expect(top).toBeGreaterThanOrEqual(0);
    expect(bottom).toBeLessThanOrEqual(globalThis.innerHeight);
  },
};

export const LoadMoreLastPageDark: Story = {
  ...LoadMoreLastPage,
  globals: { theme: "dark" },
};

/** `keep` after a refresh the server refused with a 403: the rows go, because
 *  the reader may no longer see them. */
export const DroppedOnARefusedRefresh: Story = {
  render: () => (
    <StoryProviders>
      <QueryStates
        query={{
          isPending: false,
          isError: true,
          error: new ProblemError({
            status: 403,
            detail: "You may no longer read these accounts.",
          }),
          data: { name: "Anna Weber" },
          refetch: () => undefined,
        }}
        pendingLabel="Loading the section"
        keep
      >
        <p>Anna Weber</p>
      </QueryStates>
    </StoryProviders>
  ),
};

/** A refused write: the screen's claim as the heading, the server's cause under
 *  it. Danger is the only tone it has: a blocked write is never milder. */
export const Refused: Story = {
  render: () => (
    <StoryProviders>
      <WriteRefused
        titleKey="settings.saveFailed"
        message="That signature is longer than the 2000 characters allowed."
      />
    </StoryProviders>
  ),
};

/** A heading that names the object: the title key takes parameters, here a
 *  create's record noun. */
export const RefusedNamingTheRecord: Story = {
  render: () => (
    <StoryProviders>
      <WriteRefused
        titleKey="create.notSavedNamed"
        titleValues={{ record: "Contact" }}
        message="What you typed is kept. Try again."
      />
    </StoryProviders>
  ),
};

/** The same refusal where the reader has a move: the verb sits at the end of
 *  the heading's line, and drops under the body on a phone. */
export const RefusedWithRetry: Story = {
  render: () => (
    <StoryProviders>
      <WriteRefused
        titleKey="settings.saveFailed"
        message="The connection dropped before the save landed."
        actions={<Button>Retry</Button>}
      />
    </StoryProviders>
  ),
};

const signatureFields = [
  "Display name",
  "Job title",
  "Phone",
  "Mobile",
  "Office address",
  "Website",
  "Booking link",
  "Sign-off",
  "Closing line",
  "Legal notice",
];

function SignatureDialog() {
  const titleId = useId();
  const [refused, setRefused] = useState<string | null>(null);
  return (
    <StoryProviders>
      <Modal open onClose={() => undefined} labelledBy={titleId} intent="form">
        <Heading size="large" id={titleId} className="t-h2 modal-title">
          Edit signature
        </Heading>
        <div className="form-stack">
          {signatureFields.map((label) => (
            <Field key={label} label={label}>
              {(control) => <TextInput {...control} />}
            </Field>
          ))}
          <WriteRefused titleKey="settings.saveFailed" message={refused} />
        </div>
        <div className="actions">
          <Button>Cancel</Button>
          <Button
            variant="primary"
            onClick={() =>
              setRefused(
                "That signature is longer than the 2000 characters allowed.",
              )
            }
          >
            Save
          </Button>
        </div>
      </Modal>
    </StoryProviders>
  );
}

/** A refusal that lands below the fold of a dialog scrolls up to stand above
 *  the pinned action row, so the reader sees it arrive. */
export const RefusedInADialog: Story = {
  name: "Refused inside a dialog",
  render: () => <SignatureDialog />,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async () => {
    // browser: layout, a refusal in the phone dialog sits above the action row
    const dialog = await screen.findByRole("dialog", {
      name: englishCopy["settings.signatureEdit"],
    });
    const actions = dialog.querySelector<HTMLElement>(":scope > .actions");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    const alert = await within(dialog).findByRole("alert");
    await waitFor(
      () =>
        expect(alert.getBoundingClientRect().bottom).toBeLessThanOrEqual(
          (actions?.getBoundingClientRect().top ?? 0) + 1,
        ),
      { timeout: 3000 },
    );
  },
};

function SignatureDrawer() {
  const titleId = useId();
  return (
    <StoryProviders>
      <Modal
        open
        onClose={() => undefined}
        labelledBy={titleId}
        intent="drawer"
      >
        <DrawerHead>
          <Heading size="large" id={titleId} className="t-h2 modal-title">
            Edit signature
          </Heading>
        </DrawerHead>
        <DrawerBody>
          <div className="form-stack">
            {signatureFields.map((label) => (
              <Field key={label} label={label}>
                {(control) => <TextInput {...control} />}
              </Field>
            ))}
            <WriteRefused
              titleKey="settings.saveFailed"
              message="That signature is longer than the 2000 characters allowed."
            />
          </div>
        </DrawerBody>
        <DrawerFoot className="actions">
          <Button>Cancel</Button>
          <Button variant="primary">Save</Button>
        </DrawerFoot>
      </Modal>
    </StoryProviders>
  );
}

/** In a drawer the refused save is the last thing in the body, right above the
 *  foot that holds Save. */
export const RefusedInADrawer: Story = {
  name: "Refused inside a drawer",
  render: () => <SignatureDrawer />,
};

export const RefusedInADrawerDark: Story = {
  ...RefusedInADrawer,
  name: "Refused inside a drawer, dark",
  globals: { theme: "dark" },
};
