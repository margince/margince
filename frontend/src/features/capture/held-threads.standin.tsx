import { useT } from "../../i18n";
import type { HeldThread } from "./held-threads";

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
