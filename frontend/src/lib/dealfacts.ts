import { queryOptions, useQuery } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { throwProblem } from "./problem";

type Extraction = components["schemas"]["AttachmentExtraction"];
const POLL_MS = 2000;
function isLive(extraction: Extraction | undefined): boolean {
  return extraction?.status === "queued" || extraction?.status === "running";
}
export function useDealFacts(attachmentId: string) {
  return useQuery(dealFactsQuery(attachmentId));
}

export function isBillingTerm(field: string) {
  return (
    field === "work_starts_on" ||
    field === "billing_months" ||
    field === "billing_model"
  );
}

export function dealFactsQuery(attachmentId: string) {
  return queryOptions({
    enabled: !!attachmentId,
    retry: false,
    queryKey: ["attachment-extraction", attachmentId],
    queryFn: async () => {
      // This panel reviews deal facts only: a chat reading is not a deal fact
      // and is never offered for Accept.
      const { data, error, response } = await api.GET(
        "/attachments/{id}/extraction",
        {
          params: {
            path: { id: attachmentId },
            query: { question: "deal_facts" },
          },
        },
      );
      // 204 means "nobody has read this file", not a failure. The offer to
      // read one is rendered from it.
      if (response.status === 204) {
        return null;
      }
      if (error) {
        throwProblem(error);
      }
      return data?.question === "deal_facts" ? data : null;
    },
    refetchInterval: (q) =>
      isLive(q.state.data ?? undefined) ? POLL_MS : false,
  });
}
