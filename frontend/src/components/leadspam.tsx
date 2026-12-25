import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Button } from "../design-system/atoms";
import { undoAction, useToast } from "../design-system/toast";
import { useT } from "../i18n";
import { useCanWrite } from "../lib/capability";
import { disqualifyLead, reopenLead } from "../lib/leadclosure";
import { useLeadDisqualifyReasons } from "../lib/leaddisqualifyreasons";
import { problemMessageOf } from "../lib/problem";
import { invalidateRetiredRecord } from "../lib/recordwritekeys";

export function LeadSpam({
  id,
  name,
  variant = "ghost",
}: Readonly<{
  id: string;
  /** The lead, for a list where each row draws this same word. */
  name?: string | null;
  variant?: "ghost" | "link";
}>) {
  const update = useCanWrite("lead", "update");
  const can = useCanWrite("lead", "delete") && update;
  const reasons = useLeadDisqualifyReasons(can);
  const reason = reasons.data?.find(
    (r) => r.active && r.label_key === "leadReasons.builtin.duplicate_or_spam",
  );
  const t = useT();
  const client = useQueryClient();
  const toast = useToast();
  const refresh = (leadId: string) => {
    void invalidateRetiredRecord(client, "lead", leadId);
  };
  const failed = (error: unknown) => toast.show(problemMessageOf(error, t));
  const close = useMutation({
    mutationFn: disqualifyLead(t),
    onError: failed,
    onSuccess: (_, { leadId }) => {
      refresh(leadId);
      toast.show(t("lead.spamDone"), {
        action: undoAction(t("common.undo"), () => {
          void reopenLead(leadId, t)
            .then(() => refresh(leadId))
            .catch(failed);
        }),
      });
    },
  });
  if (!can || !reason) return null;
  return (
    <Button
      variant={variant}
      action="disqualify"
      aria-label={name ? t("lead.spamNamed", { name }) : undefined}
      pending={close.isPending}
      onClick={() =>
        close.mutate({ leadId: id, reasonId: reason.id, note: null })
      }
    >
      {t("lead.spam")}
    </Button>
  );
}
