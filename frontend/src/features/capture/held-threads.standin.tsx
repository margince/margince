import { Button } from "../../design-system/atoms";
import { WriteRefused } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { useThreadAudience } from "../../lib/audienceservice";
import type { HeldThread } from "./held-threads";

// A stood-in thread is released here, because the drawer's control decides for
// the caller's own mailbox only. The press names the colleague it is for.
export function StandInDecision({ row }: Readonly<{ row: HeldThread }>) {
  const t = useT();
  const decide = useThreadAudience({
    invalidate: () => [["held-threads"]],
  });
  const member = row.on_behalf_of?.user_id;
  if (!member) {
    return null;
  }
  const decideFor = (share: boolean) =>
    decide.mutate({ threadKey: row.thread_key, share, onBehalfOf: member });
  return (
    <>
      <Button pending={decide.isPending} onClick={() => decideFor(true)}>
        {t("heldThreads.standInShare")}
      </Button>
      <Button pending={decide.isPending} onClick={() => decideFor(false)}>
        {t("heldThreads.standInKeep")}
      </Button>
      <WriteRefused
        titleKey="heldThreads.standInNotSaved"
        error={decide.error}
      />
    </>
  );
}

export function StandInCaption({ row }: Readonly<{ row: HeldThread }>) {
  const t = useT();
  if (!row.on_behalf_of) {
    return null;
  }
  return (
    <span className="t-caption">
      {t("heldThreads.standInFor", { name: row.on_behalf_of.display_name })}
    </span>
  );
}
