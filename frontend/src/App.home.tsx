import { BriefScreen, ScreenPending } from "./App.screens";
import { CardBoundary } from "./design-system/cardboundary";
import {
  declaresHomeReplacement,
  homeReplacement,
} from "./lib/extensionhome";
import { composedHomes } from "./lib/extensionscreens";
import { useMe } from "./lib/session";

// Home: the one a unit offers in the core's place, for a reader who may open
// it, else the core's own. A refused reader, a unit that is off and an
// installation with no replacement all get the core's Home, with no data change.
export function HomeRoute() {
  const me = useMe();
  if (declaresHomeReplacement() && me.isPending) {
    return <ScreenPending />;
  }
  const replacement = homeReplacement(me.data, composedHomes);
  if (!replacement) {
    return <BriefScreen />;
  }
  const UnitHome = replacement.Component;
  return (
    <div className="wrap" data-home-unit={replacement.unit}>
      <CardBoundary>
        <UnitHome />
      </CardBoundary>
    </div>
  );
}
