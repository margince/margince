"""Resolve rehearsal checks against the selected edition, without inventing results."""

import json
import re
from html import escape
from pathlib import Path

from edition import LOCALES
from history import history


def guide(data, folder, port=None, records=None):
    index = LOCALES.index(data["locale"])

    def tr(words):
        en, de, vi = words.split("|")
        return (en, de, vi)[index]

    def name(key):
        kind, n = re.fullmatch(r"([a-z]+)(\d+)", key).groups()
        i = int(n)
        if kind == "inbox":
            return data["inbox"][i]
        if kind in ("account", "document"):
            return data["accounts"][i]["display_name"]
        if kind in ("lead", "contact"):
            return data["leads" if kind == "lead" else "contacts"][i]["full_name"]
        if kind == "seat":
            return data["seats"][i]["email"]
        if kind == "product":
            return data["products"][i]["name"]
        if kind in ("deal", "offer", "room", "contract", "project"):
            return data["deals"][i + (75 if kind in ("contract", "project") else 0)]["name"]
        return events[key]["body"]

    events = {a["kind"] + str(a["index"]): a for a in history(data)}
    checks = []
    for line in Path(__file__).with_name("checks.txt").read_text().splitlines():
        code, key, text = line.split(" ", 2)
        if records is not None and key not in records and not key.startswith("inbox"):
            raise ValueError(f"{code} lacks {key}")
        checks.append(dict(id=code, record=key, evidence=name(key), check=tr(text)))
    (folder / "checks.json").write_text(json.dumps(checks, ensure_ascii=False, indent=2))

    def link(key, label):
        route = {
            "account": "companies",
            "lead": "leads",
            "contact": "contacts",
            "deal": "deals",
            "project": "projects",
        }
        kind = re.sub(r"\d+$", "", key)
        if kind == "inbox":
            return f'<a href="message-{int(key[5:])+1}.eml" download>{label}</a>'
        if kind == "document":
            return f'<a href="documents/{key[8:]}.pdf">{label}</a>'
        if kind in ("room", "offer"):
            key = "deal" + key[len(kind) :]
            kind = "deal"
        if records is None or kind not in route:
            return label
        return f'<a href="http://localhost:{int(port)}/#/{route[kind]}/{records[key]}">{label}</a>'

    out = [
        '<section id="checks"><h2>' + tr("Rehearsal checks|Prüfpunkte|Các bước kiểm tra") + "</h2>",
        "<p>"
        + tr(
            "These are expected outcomes. Some require additional actions, permissions or integrations. A link only identifies the starting record.|Dies sind Sollwerte. Einige Prüfungen erfordern weitere Schritte, Rechte oder Integrationen. Links zeigen nur den Ausgangsdatensatz.|Đây là kết quả mong đợi. Một số cần thao tác, quyền hoặc tích hợp bổ sung. Liên kết chỉ dẫn đến bản ghi ban đầu."
        )
        + "</p>",
    ]
    for c in checks:
        out.append(
            f'<p id="{c["id"]}"><b>{c["id"]}</b> · {escape(c["check"])}<br><small>{link(c["record"], escape(c["evidence"]))}</small></p>'
        )
    out.append("</section>")
    return link, out
