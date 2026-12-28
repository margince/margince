"""Report likely rehearsal impact. A reviewer decides whether the examples still fit."""

import os
import subprocess
from pathlib import Path

GROUPS = {
    "ai": "AT",
    "analytics": "Q",
    "automations": "DT",
    "booking": "M",
    "brief": "H",
    "capture": "EL",
    "companies": "R",
    "contacts": "RX",
    "deals": "DPO",
    "import": "XL",
    "leads": "L",
    "lists": "X",
    "mail": "E",
    "onboarding": "TH",
    "privacy": "T",
    "projects": "F",
    "records": "X",
    "settings": "T",
    "sign-in": "T",
    "voice-knowledge": "ER",
    "worklist": "HE",
    "activities": "EM",
    "finance": "F",
    "offers": "O",
    "calendar": "M",
    "agents": "A",
    "mcp": "A",
    "pipelines": "P",
    "home": "H",
    "identity": "T",
    "contracts": "F",
    "products": "O",
}


def impact(paths):
    groups = set()
    unknown = set()
    for path in paths:
        for prefix in ("frontend/src/features/", "backend/internal/modules/", "extensions/"):
            if path.startswith(prefix):
                name = path[len(prefix) :].split("/")[0]
                if name in GROUPS:
                    groups.update(GROUPS[name])
                else:
                    unknown.add(prefix + name)
        if path.startswith("frontend/src/app/settings/"):
            groups.update(GROUPS["settings"])
        for area in (
            "backend/api/",
            "backend/internal/compose/",
            "frontend/src/i18n/",
            "frontend/src/components/",
            "frontend/src/design-system/",
            "backend/migrations/",
            "frontend/src/lib/",
        ):
            if path.startswith(area):
                unknown.add(area)
    return groups, unknown


if __name__ == "__main__":
    base = os.environ.get("DEMO_BASE", "origin/main")
    ref = subprocess.run(["git", "merge-base", base, "HEAD"], capture_output=True, text=True)
    if ref.returncode:
        print("No comparison base. Review all groups.")
    else:
        paths = subprocess.check_output(
            ["git", "diff", "--name-only", ref.stdout.strip()], text=True
        ).splitlines()
        paths += subprocess.check_output(
            [
                "git",
                "ls-files",
                "--others",
                "--exclude-standard",
                "--",
                "frontend/src",
                "backend",
                "extensions",
            ],
            text=True,
        ).splitlines()
        groups, unknown = impact(paths)
        for group in sorted(groups):
            codes = [
                line.split()[0]
                for line in Path(__file__).with_name("checks.txt").read_text().splitlines()
                if line.startswith(group)
            ]
            if not codes:
                raise SystemExit(f"No examples for {group}")
            print("Review", codes[0], "through", codes[-1])
        for area in sorted(unknown):
            print("Needs manual coverage review:", area)
