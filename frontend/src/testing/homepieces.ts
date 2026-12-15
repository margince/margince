// Home fetches these lazily once idle (warmWhenIdle). Suites that switch that
// warm-up off import this file, so their first open never waits on a cold chunk.
import "../components/meetingbrief/drawer";
import "../features/automations/approvaldrawer";
import "../features/brief/brief.weekly";
import "../features/brief/brief.weeklypage";
import "../features/brief/home.drawer";
import "../features/worklist/taskdetailmodal";
import "../features/worklist/worklist";
import "../features/worklist/worklist.pane";
