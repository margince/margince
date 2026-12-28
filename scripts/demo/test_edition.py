"""Check the contract a presenter can depend on before loading a database."""

import json
import re
import tempfile
import unittest
from collections import Counter
from datetime import date, timedelta
from pathlib import Path
from email import policy
from email.parser import BytesParser
from impact import impact
from portfolio import allocations, brief

from edition import LOCALES, build
from export import export
from guide import guide
from history import history
from mail import addresses, seller_seat, timestamp


class Editions(unittest.TestCase):
    def test_promises_follow_the_local_business_calendar(self):
        for locale in LOCALES:
            for day in (date(2028, 3, 3), date(2028, 3, 4), date(2028, 3, 5)):
                with self.subTest(locale=locale, day=day):
                    events = {f"{e['kind']}{e['index']}": e for e in history(build(locale, day))}
                    self.assertEqual(events["task711"]["day"], "2028-03-06")
                    self.assertIn(events["task711"]["day"], events["email7"]["body"])
                    self.assertIn(events["meeting8"]["day"], events["task2"]["body"])
                    for task, mail in ((710, 0), (712, 1128), (2, 1129), (705, 1130), (706, 1131)):
                        request = events[f"email{mail}"]
                        self.assertFalse(request["outbound"])
                        self.assertEqual(request["links"], events[f"task{task}"]["links"])

    def test_rehearsals(self):
        groups = dict(H=15, L=17, R=16, E=32, M=8, D=23, P=14, O=9, F=10, Q=11, X=10, A=22, T=13)
        ids = [f"{group}{n:02}" for group, size in groups.items() for n in range(1, size + 1)]
        for locale in LOCALES:
            with self.subTest(locale=locale), tempfile.TemporaryDirectory() as temp:
                folder = Path(temp)
                export(locale, date(2028, 2, 29), folder)
                checks = json.loads((folder / "checks.json").read_text())
                self.assertEqual(ids, [item["id"] for item in checks])
                self.assertTrue(all(c["check"] and c["evidence"] for c in checks))
                data = json.loads((folder / "edition.json").read_text())
                self.assertEqual(40, len(set(s["id"] for s in data["stories"])))
                self.assertEqual(40, len(set(c["email"] for c in data["cards"])))
                self.assertTrue(all("2028-03-08" in c["transcript"] for c in data["cards"]))
                with self.assertRaisesRegex(ValueError, "H01 lacks email0"):
                    guide(data, folder, 8081, {})

    def test_guide_destinations(self):
        for locale in LOCALES:
            with self.subTest(locale=locale), tempfile.TemporaryDirectory() as temp:
                folder = Path(temp)
                day = date(2028, 2, 29)
                export(locale, day, folder)
                offline = (folder / "index.html").read_text()
                self.assertNotIn("http://", offline)
                ids = re.findall(r' id="([^"]+)"', offline)
                self.assertEqual(len(ids), len(set(ids)))
                self.assertTrue(set(re.findall(r'href="#([^"]+)"', offline)) <= set(ids))
                checks = json.loads((folder / "checks.json").read_text())
                records = {item["record"]: item["record"] for item in checks}
                for kind, count in (("deal", 250), ("contact", 1200), ("lead", 800), ("account", 350)):
                    records.update({f"{kind}{i}": f"{kind}{i}" for i in range(count)})
                export(locale, day, folder, 8081, records)
                html = (folder / "index.html").read_text()
                root = f"http://{locale}.localhost:8081/#/"
                self.assertIn(f'href="{root}home"', html)
                self.assertTrue(all(url.startswith(root) for url in re.findall(r'href="(http:[^"]+)"', html)))
                for check, target in (
                    ("H01", "deals/deal32"),
                    ("H02", "deals/deal0"),
                    ("O08", "deals/deal75"),
                ):
                    self.assertIn(f'href="{root}{target}"', html.split(f'id="{check}"')[1].split("</p>")[0])
                self.assertIn(
                    f'href="{root}leads/lead0"', html.split('id="forge.inquiry"')[1].split("</h2>")[0]
                )

    def test_activity_targets(self):
        data = build("en", date(2028, 2, 29))
        emails = {a["index"]: a for a in history(data) if a["kind"] == "email"}
        self.assertEqual({"lead": 0}, emails[8]["links"])
        self.assertEqual(data["leads"][0]["email"], addresses(data, emails[8])[0])
        self.assertEqual({"contact": 1, "deal": 0}, emails[9]["links"])
        self.assertEqual(data["seats"][0]["email"], addresses(data, emails[9])[0])
        self.assertEqual(2, emails[11]["links"]["deal"])
        self.assertNotIn(data["deals"][2]["stage"], ("Won", "Lost"))

    def test_conversations_belong_to_their_seller(self):
        for locale in LOCALES:
            data = build(locale, date(2028, 2, 29))
            upcoming = []
            for event in history(data):
                if event["kind"] == "meeting" and event["day"] > data["day"]:
                    upcoming.append(seller_seat(data, event))
                if event["kind"] != "email":
                    continue
                seat = seller_seat(data, event)
                if event["index"] < 8:
                    self.assertEqual(10, seat)
                elif "lead" in event["links"]:
                    self.assertEqual(data["leads"][event["links"]["lead"]]["owner"], seat)
                elif "deal" in event["links"]:
                    self.assertEqual(data["deals"][event["links"]["deal"]]["owner"], seat)
            self.assertEqual(["admin"] * 4, upcoming)

    def test_mail(self):
        for locale in LOCALES:
            with tempfile.TemporaryDirectory() as temp:
                folder = Path(temp)
                export(locale, date(2028, 2, 29), folder)
                messages = [
                    BytesParser(policy=policy.default).parsebytes(path.read_bytes())
                    for path in sorted(folder.glob("*.eml"))
                ]
                data = build(locale, date(2028, 2, 29))
                correspondence = {e["body"] for e in history(data) if e["kind"] == "email"}
                self.assertTrue(correspondence.isdisjoint(data["inbox"][1:6]))
                self.assertIn(data["inbox"][0], correspondence)
                self.assertEqual(8, len(messages))
                for i in range(1, 6):
                    self.assertIn(f"<exercise-{i}@lattice.example>", [m["Message-ID"] for m in messages])
                self.assertEqual(0, messages[0]["Date"].datetime.hour)
                self.assertEqual(date(2028, 2, 29), messages[0]["Date"].datetime.date())
                self.assertEqual(8, len(set(m["Message-ID"] for m in messages)))
                self.assertTrue(all(m["To"] == "seat10@lattice.example" for m in messages[:7]))
                self.assertEqual(messages[7]["From"], messages[0]["To"])
                self.assertEqual("auto-replied", messages[3]["Auto-Submitted"])
                self.assertTrue(str(messages[4]["From"]).startswith("postmaster@"))
                self.assertIn("20280302T090000Z", messages[5].get_payload(1).get_content())

    def test_impact(self):
        groups, unknown = impact(
            [
                "frontend/src/features/leads/view.ts",
                "frontend/src/app/settings/page.tsx",
                "backend/migrations/new.sql",
                "frontend/src/components/form.ts",
                "frontend/src/design-system/control.tsx",
                "frontend/src/features/other/list.ts",
            ]
        )
        self.assertEqual({"L", "T"}, groups)
        self.assertIn("frontend/src/design-system/", unknown)
        self.assertEqual(4, len(unknown))

    def test_population(self):
        for locale in LOCALES:
            data = build(locale, date(2027, 1, 1))
            self.assertEqual(
                [350, 1050, 800, 250, 25, 15],
                [len(data[k]) for k in ("accounts", "contacts", "leads", "deals", "products", "seats")],
            )
            identities = data["contacts"] + data["leads"] + data["seats"]
            self.assertEqual(len(identities), len({c["email"] for c in identities}))
            self.assertTrue(all(c["email"].endswith(".example") for c in identities))
            self.assertEqual(
                Counter(
                    new=25,
                    engaged=45,
                    waiting=60,
                    outbound=120,
                    converted=150,
                    disqualified=120,
                    dormant=280,
                ),
                Counter(l["group"] for l in data["leads"]),
            )
            self.assertEqual(
                Counter(Qualified=20, Discovery=18, Proposal=22, Negotiation=15, Won=105, Lost=70),
                Counter(d["stage"] for d in data["deals"]),
            )
            self.assertEqual(
                [4000000, 6000000], [d["amount_minor"] for d in data["deals"] if d["owner"] == 10]
            )
            price = [p["unit_price_minor"] for p in data["products"]]
            self.assertEqual(4000000, 2 * price[0] + price[16])
            rows = list(history(data))
            self.assertEqual(
                Counter(email=6000, message=800, meeting=450, call=250, task=716, note=600),
                Counter(a["kind"] for a in rows),
            )
            self.assertEqual(len(rows), len({(a["kind"], a["index"]) for a in rows}))
            self.assertEqual(8, len(data["inbox"]))
            for i in range(1, 40, 5):
                self.assertEqual(2, sum(c["account"] == i for c in data["contacts"]))
                self.assertEqual("2026-10-10", max(a["day"] for a in rows if a["account"] == i))

    def test_default_home(self):
        for locale in LOCALES:
            data = build(locale, date(2027, 1, 1))
            deals = [d for d in data["deals"] if d["owner"] == "admin"]
            self.assertEqual(4, len(deals))
            self.assertEqual(5450000, sum(d["amount_minor"] for d in deals))
            self.assertEqual(6, sum(l["owner"] == "admin" for l in data["leads"]))
            tasks = [e for e in history(data) if e.get("assignee") == "admin"]
            self.assertEqual(13, len({e["subject"] for e in tasks}))
            self.assertEqual("reply", next(e["task_type"] for e in tasks if e["index"] == 2))
            self.assertTrue(all(e["task_type"] for e in tasks))
            self.assertEqual(2, sum(e["day"] < data["day"] for e in tasks))
            self.assertEqual(7, sum(e["day"] == data["day"] for e in tasks))
            for task in tasks:
                self.assertFalse(task.get("completed"))
                if task.get("lead") is not None:
                    self.assertEqual("admin", data["leads"][task["lead"]]["owner"])
                else:
                    self.assertIn(task["account"], [d["account"] for d in deals])

    def test_commercial_context(self):
        for locale in LOCALES:
            data = build(locale, date(2028, 2, 29))
            for n, deal in enumerate(data["deals"]):
                lines = allocations(data, n)
                self.assertEqual(deal["amount_minor"], sum(amount for _, amount in lines))
                company = data["accounts"][deal["account"]]
                self.assertTrue(
                    all(data["products"][p]["name"].startswith(company["product"]) for p, _ in lines)
                )
                self.assertIn(data["contacts"][deal["account"]]["full_name"], brief(data, deal))
            events = list(history(data))
            booked = [e for e in events if e["kind"] == "meeting" and e["day"] > data["day"]]
            self.assertEqual(4, len(booked))
            self.assertEqual(4, len({meeting["subject"] for meeting in booked}))
            for meeting in booked:
                self.assertTrue(
                    any(
                        m["kind"] == "email"
                        and m["links"] == meeting["links"]
                        and not m["outbound"]
                        and meeting["day"] in m["body"]
                        for m in events
                    )
                )
            for chat in (
                e for e in events if e["kind"] == "message" and e["index"] >= 6 and not e["outbound"]
            ):
                self.assertTrue(
                    any(
                        m["kind"] == "meeting" and m["links"] == chat["links"] and m["day"] in chat["body"]
                        for m in events
                    )
                )

    def test_evidence(self):
        for locale in LOCALES:
            data = build(locale, date(2028, 2, 27))
            identities = data["contacts"] + data["leads"]
            names = [p["full_name"] for p in identities] + [s["display_name"] for s in data["seats"]]
            self.assertEqual(len(names), len({name.split()[-1].casefold() for name in names}))
            for p in identities:
                self.assertEqual(data["accounts"][p["account"]]["domain"], p["email"].split("@")[1])
                self.assertTrue(p["title"])
            for company in data["accounts"]:
                self.assertTrue(
                    company["description"] and company["address"]["city"] and company["size_band"]
                )
                self.assertEqual({"company", "market", "offering"}, {f[0] for f in company["facts"]})
            rows = list(history(data))
            mail = [e for e in rows if e["kind"] == "email"]
            self.assertEqual(len(mail), len({e["body"] for e in mail}))
            for kind in ("deal", "contact", "lead"):
                expected = {n for n, row in enumerate(data[kind + "s"]) if row.get("group") != "dormant"}
                self.assertEqual(expected, {e["links"][kind] for e in mail if kind in e["links"]})
            threads = {}
            for event in rows:
                links = event["links"]
                for entity, n in links.items():
                    self.assertEqual(event["account"], data[entity + "s"][n]["account"])
                if "deal" in links:
                    deal = data["deals"][links["deal"]]
                    if deal["stage"] in ("Won", "Lost"):
                        self.assertLessEqual(event["day"], deal["close"])
                if event["kind"] != "email":
                    continue
                self.assertTrue(event["body"].strip() and event["subject"].strip())
                key = event.get("thread", event["index"])
                threads.setdefault(key, []).append(event)
            for thread in threads.values():
                self.assertEqual(1, len({frozenset(addresses(data, e)) for e in thread}))
                self.assertEqual(1, len({e["subject"] for e in thread}))
                self.assertEqual(len(thread), len({timestamp(data, e) for e in thread}))
            for n, lead in enumerate(data["leads"]):
                direction = [e["outbound"] for e in mail if e.get("lead") == n]
                if lead["group"] == "new":
                    self.assertEqual([False], direction)
                elif lead["group"] == "outbound":
                    self.assertEqual([True], direction)
                elif lead["group"] == "waiting":
                    self.assertTrue(direction[-1])
                elif lead["group"] == "dormant":
                    self.assertFalse(direction)
                else:
                    self.assertEqual({True, False}, set(direction))
            for task in (e for e in rows if e["kind"] == "task" and not e.get("completed")):
                self.assertTrue(
                    any(e["links"] == task["links"] and e["day"] <= task["day"] for e in mail), task
                )

    def test_drawing_promise(self):
        for day, due in ((date(2028, 2, 28), "2028-02-29"), (date(2028, 3, 3), "2028-03-06")):
            for locale in LOCALES:
                data = build(locale, day)
                self.assertIn(due, data["inbox"][7])
                self.assertIn(
                    due, next(e["body"] for e in history(data) if e["kind"] == "email" and e["index"] == 7)
                )

    def test_anchor(self):
        for day in [date(2027, 12, 31), date(2028, 2, 22), date(2028, 3, 25)]:
            data = build("en", day)
            self.assertEqual(str(day + timedelta(days=8)), data["deals"][32]["close"])
            self.assertEqual(str(day + timedelta(days=21)), data["deals"][0]["close"])
            self.assertIn(str(day + timedelta(days=4)), data["inbox"][6])
            self.assertEqual(data, build("en", day))
            self.assertTrue(
                all(a["day"] <= data["day"] for a in history(data) if a["kind"] not in ("meeting", "task"))
            )


if __name__ == "__main__":
    unittest.main()
