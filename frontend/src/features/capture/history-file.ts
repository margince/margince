// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { type Mailbox, statusQueryKey } from "../../lib/backfill-run";
import { postMultipartProgress } from "../../lib/multipart";
import { unwrap } from "../../lib/problem";

// The file path of the connect-time import: an Outlook data file uploaded,
// previewed, then started. The run it starts is read and stopped through the
// ordinary history operations (backfill-run.ts), so this hook owns only the
// two calls that are new.

export type HistoryFilePreview = components["schemas"]["HistoryFilePreview"];

function uploadPath(mailbox: Mailbox): string {
  const base = `/v1/connectors/${encodeURIComponent(mailbox.provider)}/backfill/file`;
  return mailbox.id
    ? `${base}?connection_id=${encodeURIComponent(mailbox.id)}`
    : base;
}

// onStarted runs when the start is accepted. It is the mutation's own callback
// and not one passed to mutate(), because the dialog may be left (Back) while
// the request is still out, and a callback given at mutate() is then dropped.
export function useHistoryFile(mailbox: Mailbox, onStarted: () => void) {
  const qc = useQueryClient();
  const [progress, setProgress] = useState(0);

  const upload = useMutation({
    mutationFn: async (file: File) => {
      setProgress(0);
      // The contract types the 200 body; this call sits outside the generated
      // client only because it must report bytes sent.
      return (await postMultipartProgress(
        uploadPath(mailbox),
        file,
        setProgress,
      )) as HistoryFilePreview;
    },
  });

  const start = useMutation({
    mutationFn: async (pick: { fileRef: string; folderIds: string[] }) =>
      unwrap(
        await api.POST("/connectors/{provider}/backfill/file/start", {
          params: {
            path: { provider: mailbox.provider },
            ...(mailbox.id && { query: { connection_id: mailbox.id } }),
          },
          body: { file_ref: pick.fileRef, folder_ids: pick.folderIds },
        }),
      ),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: statusQueryKey(mailbox) });
      onStarted();
    },
  });

  return { upload, start, progress };
}
