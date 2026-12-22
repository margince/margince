import { api } from "../api/client";
import type { Translator } from "../i18n";
import { unwrap } from "./problem";

export function disqualifyLead(t: Translator) {
  return async (closure: {
    leadId: string;
    reasonId: string;
    note: string | null;
  }) => {
    return unwrap(
      await api.DELETE("/leads/{id}", {
        params: { path: { id: closure.leadId } },
        body: { reason_id: closure.reasonId, note: closure.note },
      }),
      t,
    );
  };
}

export async function reopenLead(id: string, t: Translator) {
  return unwrap(
    await api.POST("/leads/{id}/reopen", {
      params: { path: { id } },
    }),
    t,
  );
}
