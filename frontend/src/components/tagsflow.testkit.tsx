// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";
import { RecordDetails } from "../design-system/recorddetails";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../testing/story-utils";
import { useTagsFlow, useTagsRow } from "./tagsflow";

export const tagged = {
  data: [
    {
      tag_id: "t-1",
      name: "Fleet",
      archived: false,
      assigned_at: "2026-01-02T00:00:00Z",
    },
  ],
  withheld: false,
};

function Registration() {
  const record = { id: "d-1", writable: true };
  const rows = useTagsRow("deal", record);
  const tags = useTagsFlow("deal", record);
  return (
    <>
      <RecordDetails
        sections={[
          {
            key: "registration",
            label: "Registration",
            rows,
            edit: tags.flow && { onEdit: tags.flow.open },
          },
        ]}
      />
      {tags.element}
    </>
  );
}

/** A deal's Registration section, whose Tags row reads `tags` for a seat with `grant`. */
export function Page({
  grant,
  tags = tagged,
  client,
  routes,
}: Readonly<{
  grant: ("read" | "update")[];
  tags?: unknown;
  client?: QueryClient;
  routes?: RouteMap;
}>) {
  installFetchStub({
    "GET /me": meRoute({ deal: grant, tag: ["read"] }, { seat: "full" }),
    "GET /records/deal/d-1/tags": () => jsonResponse(tags),
    ...routes,
  });
  return (
    <StoryProviders client={client}>
      <ToastProvider>
        <Registration />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
}
