import { DealStatusBadge } from "../../components/dealstatusbadge";
import { Badge } from "../../design-system/atoms";
import { StatusBadge } from "../../design-system/statusbadge";
import { useT } from "../../i18n";
import type { Deal } from "./deals";

// The pills under the deal's name. They say whose move it is and when a buyer
// is owed a reply. Then come the deal's outcome and, as on the board card,
// whether it is archived. An open deal has no outcome: the stage chip says
// where it stands, and "Open" beside it would say it twice.
export function DealPulsePills({
  status,
  archived,
  yourMove,
}: Readonly<{ status: Deal["status"]; archived: boolean; yourMove: boolean }>) {
  const t = useT();
  return (
    <>
      {yourMove && (
        <StatusBadge
          kind="attention"
          label={t("deal.standing.teamReply")}
          dot
        />
      )}
      {status !== "open" && <DealStatusBadge status={status} />}
      {archived && <Badge tone="warning">{t("deal.archived")}</Badge>}
    </>
  );
}
