// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { WriteRefused } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import { useT } from "../../i18n";
import { companyDocumentsKey, fileListKeys } from "../../lib/attachmentkeys";
import { attachmentTitle } from "../../lib/attachmentlink";
import { unwrap } from "../../lib/problem";

// The company's documents, read a page at a time at the endpoint's largest
// size. A mail's signed PDF is saved on the company, so this is the list it
// appears in. The walk is bounded, so one company's library cannot turn the
// picker into an unbounded series of requests.
const PICKER_PAGE_LIMIT = 200;
const PICKER_MAX_PAGES = 10;

async function companyDocuments(companyId: string) {
  const documents = [];
  let cursor: string | undefined;
  for (let page = 0; page < PICKER_MAX_PAGES; page += 1) {
    const body = unwrap(
      await api.GET("/companies/{id}/documents", {
        params: {
          path: { id: companyId },
          query: { limit: PICKER_PAGE_LIMIT, cursor },
        },
      }),
    );
    documents.push(...(body?.data ?? []));
    cursor = body?.page?.next_cursor ?? undefined;
    if (!body?.page?.has_more || !cursor) {
      break;
    }
  }
  return documents;
}

/**
 * AttachExistingDocument files a document the company already holds, such as a
 * signed PDF that arrived by mail, as paper for this contract.
 *
 * It lists the company's documents, leaving out those filed on any contract:
 * the server refuses to move paper between contracts. Picking one files it at once. The server moves the category to
 * `contract` where it only said how the file arrived, so the paper counts for
 * the win check. It draws nothing while there is nothing to pick.
 */
export function AttachExistingDocument({
  companyId,
  contractID,
}: Readonly<{ companyId: string; contractID: string }>) {
  const t = useT();
  const queryClient = useQueryClient();
  const documents = useQuery({
    queryKey: [...companyDocumentsKey(companyId), "attachable"],
    queryFn: () => companyDocuments(companyId),
  });
  const attach = useMutation({
    mutationFn: async (attachmentId: string) =>
      unwrap(
        await api.PUT("/attachments/{id}/contract", {
          params: { path: { id: attachmentId } },
          body: { contract_id: contractID },
        }),
      ),
    onSuccess: () => {
      for (const queryKey of [
        ["contractPaper", companyId],
        ["companyContracts", companyId],
        ["company360", companyId],
        companyDocumentsKey(companyId),
        ...fileListKeys({ entityType: "company", entityId: companyId }),
      ]) {
        queryClient.invalidateQueries({ queryKey });
      }
    },
  });

  const options = (documents.data ?? [])
    .filter((doc) => !doc.contract_id)
    .map((doc) => ({ value: doc.id, label: attachmentTitle(doc) }));
  if (options.length === 0) {
    return null;
  }
  return (
    <>
      <Select
        aria-label={t("contracts.form.attachExisting")}
        placeholder={t("contracts.form.attachExisting")}
        value=""
        options={options}
        aria-busy={attach.isPending}
        disabled={attach.isPending}
        onChange={(attachmentId) => attach.mutate(attachmentId)}
      />
      <WriteRefused
        titleKey="contracts.form.attachExistingFailed"
        error={attach.error}
      />
    </>
  );
}
