// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { FocusCard } from "../design-system/focuscard";
import { useT } from "../i18n";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { ClaimRefused, claimStep } from "./claimstep";

const LENA = "0b9f3c2a-6d7e-4c1b-9a8f-1e2d3c4b5a70";

type Shown = Readonly<{
  kind: "lead" | "contact";
  ownerId?: string;
  isPending?: boolean;
  isError?: boolean;
}>;

// The step on its card, under the banner a refused claim leaves.
function ClaimCard({
  kind,
  ownerId,
  isPending = false,
  isError = false,
}: Shown) {
  const t = useT();
  const claim = {
    isPending,
    isError,
    error: isError ? new Error("version skew") : null,
    mutate: () => undefined,
  };
  return (
    <>
      <ClaimRefused kind={kind} ownerId={ownerId} claim={claim} />
      <FocusCard
        status={{
          word: t("lead.statusNew"),
          tone: "neutral",
          writtenBy: "deterministic",
        }}
        steps={ownerId ? [] : [claimStep(kind, 1, claim, t)]}
      />
    </>
  );
}

function shown(props: Shown) {
  return () => {
    installFetchStub({
      "GET /users/names": () =>
        jsonResponse({ data: [{ id: LENA, display_name: "Lena Fischer" }] }),
    });
    return (
      <StoryProviders>
        <ClaimCard {...props} />
      </StoryProviders>
    );
  };
}

const meta: Meta = {
  title: "Records/Claim step",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

/** A lead nobody owns yet. */
export const Lead: Story = { render: shown({ kind: "lead" }) };

/** A contact nobody owns yet. */
export const Contact: Story = { render: shown({ kind: "contact" }) };

/** The claim is on its way. */
export const Claiming: Story = {
  render: shown({ kind: "lead", isPending: true }),
};

/** A colleague was first, and the banner names them. */
export const Taken: Story = {
  render: shown({ kind: "lead", ownerId: LENA, isError: true }),
};

/** The claim failed and the lead still has no owner. */
export const Refused: Story = {
  render: shown({ kind: "lead", isError: true }),
};
