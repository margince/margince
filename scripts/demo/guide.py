"""Resolve rehearsal checks against the selected edition, without inventing results."""

import json
import re
from html import escape
from itertools import groupby
from pathlib import Path

from edition import LOCALES
from history import history


TOPICS = {
    "H": "Home|Startseite|Trang chủ",
    "L": "Leads|Leads|Khách hàng tiềm năng",
    "R": "Research|Recherche|Nghiên cứu",
    "E": "Email|E-Mail|Email",
    "M": "Meetings|Termine|Cuộc họp",
    "D": "Deals|Deals|Thương vụ",
    "P": "Pipeline|Pipeline|Quy trình bán hàng",
    "O": "Offers|Angebote|Báo giá",
    "F": "Delivery and billing|Projekte und Abrechnung|Dự án và thanh toán",
    "Q": "Forecast|Prognose|Dự báo",
    "X": "Find records|Datensätze finden|Tìm hồ sơ",
    "A": "Assistant and MCP|Assistent und MCP|Trợ lý và MCP",
    "T": "Automation and access|Automatisierung und Zugriff|Tự động hóa và quyền truy cập",
}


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
        if kind == "project":
            return data["accounts"][data["deals"][75 + i]["account"]]["display_name"]
        if kind in ("deal", "offer", "room", "contract"):
            return data["deals"][i + (75 if kind == "contract" else 0)]["name"]
        return events[key]["body"]

    events = {a["kind"] + str(a["index"]): a for a in history(data)}
    checks = []
    for line in Path(__file__).with_name("checks.txt").read_text().splitlines():
        code, key, text = line.split(" ", 2)
        if records is not None and key not in records and not key.startswith("inbox"):
            raise ValueError(f"{code} lacks {key}")
        checks.append(dict(id=code, record=key, evidence=name(key), check=tr(text)))
    (folder / "checks.json").write_text(json.dumps(checks, ensure_ascii=False, indent=2))

    # Cookies are shared across ports. Keep each language off the other sessions.
    app = f'http://{data["locale"]}.localhost:{int(port)}/#' if records is not None else None

    def destination(key):
        if key not in events:
            return key
        links = events[key]["links"]
        entity = next(kind for kind in ("lead", "deal", "contact") if kind in links)
        return entity + str(links[entity])

    def link(key, label):
        if key == "home":
            return f'<a href="{app}/home">{label}</a>' if app else label
        key = destination(key)
        route = {
            "account": "companies",
            "lead": "leads",
            "contact": "contacts",
            "deal": "deals",
            "project": "projects",
        }
        kind = key.rstrip("0123456789")
        if kind == "inbox":
            return f'<a href="message-{int(key[5:])+1}.eml" download>{label}</a>'
        if kind == "document":
            return f'<a href="documents/{key[8:]}.pdf">{label}</a>'
        if kind in ("room", "offer"):
            key = "deal" + key[len(kind) :]
            kind = "deal"
        if kind == "contract":
            key = "deal" + str(75 + int(key[8:]))
            kind = "deal"
        if records is None or kind not in route:
            return label
        return f'<a href="{app}/{route[kind]}/{records[key]}">{label}</a>'

    out = [
        '<section id="checks"><h2>' + tr("Rehearsal checks|Prüfpunkte|Các bước kiểm tra") + "</h2>",
        "<p>"
        + tr(
            "These are expected outcomes. Some require additional actions, permissions or integrations. A link only identifies the starting record.|Dies sind Sollwerte. Einige Prüfungen erfordern weitere Schritte, Rechte oder Integrationen. Links zeigen nur den Ausgangsdatensatz.|Đây là kết quả mong đợi. Một số cần thao tác, quyền hoặc tích hợp bổ sung. Liên kết chỉ dẫn đến bản ghi ban đầu."
        )
        + "</p>",
    ]
    nav = []
    for code, rows in groupby(checks, key=lambda item: item["id"][0]):
        topic = tr(TOPICS[code])
        nav.append(f'<a href="#topic-{code}">{topic}</a>')
        out.append(f'<h3 id="topic-{code}">{topic} <a href="#checks">↑</a></h3>')
        for row in rows:
            key = row["record"]
            label = escape(row["evidence"])
            if key in events:
                label = escape(name(destination(key))) + " · " + label
            out.append(
                f'<p id="{row["id"]}"><b>{row["id"]}</b> · {escape(row["check"])}'
                f'<br><small>{link(key, label)}</small></p>'
            )
    out.insert(1, "<nav>" + " ".join(nav) + "</nav>")
    out.append("</section>")
    return link, out
