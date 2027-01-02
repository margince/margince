"""Check the contract a presenter can depend on before loading a database."""

import json
import re
import tempfile
import unittest
from collections import Counter
from datetime import date, timedelta
from pathlib import Path
from unittest import mock
from email import policy
from email.parser import BytesParser
from impact import impact
from portfolio import allocations, brief

from edition import LOCALES, build
from export import export
from guide import guide
from history import history
from load import Seed
from localize import CURRENCY, PER_EURO, local_amount, minor_units, text_date
from mail import addresses, seller_seat, timestamp
from identities import FAMILIES, FOREIGN, GIVEN, IDENTITIES, PUBLIC_FIGURES, address, ascii_words


def money(euros, locale):
    return minor_units(local_amount(euros, locale), CURRENCY[locale])


class Editions(unittest.TestCase):
    def test_promises_follow_the_local_business_calendar(self):
        for locale in LOCALES:
            for day in (date(2028, 3, 3), date(2028, 3, 4), date(2028, 3, 5)):
                with self.subTest(locale=locale, day=day):
                    events = {f"{e['kind']}{e['index']}": e for e in history(build(locale, day))}
                    self.assertEqual(events["task711"]["day"], "2028-03-06")
                    self.assertIn(text_date(events["task711"]["day"], locale), events["email7"]["body"])
                    self.assertIn(text_date(events["meeting8"]["day"], locale), events["task2"]["body"])
                    unfilled = [name for name, e in events.items() if "{date}" in (e["subject"] or "") + (e["body"] or "")]
                    self.assertEqual([], unfilled)
                    for task, mail in ((710, 0), (712, 1128), (2, 1129), (705, 1130), (706, 1131)):
                        request = events[f"email{mail}"]
                        self.assertFalse(request["outbound"])
                        self.assertEqual(request["links"], events[f"task{task}"]["links"])

    def test_rehearsals(self):
        groups = dict(H=15, L=17, R=17, E=32, M=8, D=23, P=14, O=9, F=10, Q=11, X=10, A=22, T=13)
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
                self.assertTrue(all(text_date("2028-03-08", locale) in c["transcript"] for c in data["cards"]))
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
                [money(40000, locale), money(60000, locale)],
                [d["amount_minor"] for d in data["deals"] if d["owner"] == 10],
            )
            price = [p["unit_price_minor"] for p in data["products"]]
            self.assertEqual(money(40000, locale), 2 * price[0] + price[16])
            self.assertEqual({CURRENCY[locale]}, {r["currency"] for r in data["deals"] + data["products"]})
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
            self.assertEqual(money(54500, locale), sum(d["amount_minor"] for d in deals))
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
                        and text_date(meeting["day"], locale) in m["body"]
                        for m in events
                    )
                )
            for chat in (
                e for e in events if e["kind"] == "message" and e["index"] >= 6 and not e["outbound"]
            ):
                self.assertTrue(
                    any(
                        m["kind"] == "meeting"
                        and m["links"] == chat["links"]
                        and text_date(m["day"], locale) in chat["body"]
                        for m in events
                    )
                )

    def test_evidence(self):
        for locale in LOCALES:
            data = build(locale, date(2028, 2, 27))
            identities = data["contacts"] + data["leads"]
            names = [p["full_name"] for p in identities] + [s["display_name"] for s in data["seats"]]
            # Vietnamese names repeat family and given names, so the full name identifies them.
            parts = (name if locale == "vi" else name.split()[-1] for name in names)
            self.assertEqual(len(names), len({part.casefold() for part in parts}))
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
                self.assertIn(text_date(due, locale), data["inbox"][7])
                self.assertIn(
                    text_date(due, locale),
                    next(e["body"] for e in history(data) if e["kind"] == "email" and e["index"] == 7),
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


# Wire values the screen renders in its own words.
API_FIELDS = {"day", "close", "created", "origin"}
STYLE_PAGE = Path(__file__).parents[2] / "docs/reference/ui-copy-style-vi.md"


def strings(value):
    if isinstance(value, str):
        yield value
    elif isinstance(value, list):
        for item in value:
            yield from strings(item)
    elif isinstance(value, dict):
        for key, item in value.items():
            if key not in API_FIELDS:
                yield from strings(item)


def retired_words():
    vocabulary = STYLE_PAGE.read_text().split("\n## Vocabulary\n")[1].split("\n## ")[0]
    never = (line.split("|")[-2] for line in vocabulary.splitlines() if line.startswith("|"))
    listed = {word for cell in never for word in re.findall(r"`([^`]+)`", cell)}
    # "suất" is retired only as a licensed seat; "xác suất" keeps it.
    return listed - {"suất"} | {"cơ hội", "trợ lý", "tác nhân", "phòng giao dịch"}


def self_references(text):
    forms = set()
    rest = text.casefold()
    if "chúng tôi" in rest:
        forms.add("chúng tôi")
        rest = rest.replace("chúng tôi", "")
    forms.update(form for form in ("tôi", "mình", "em") if re.search(rf"\b{form}\b", rest))
    return forms


class VietnameseEdition(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        day = date(2028, 2, 29)
        cls.data = build("vi", day)
        cls.rows = list(history(cls.data))
        with tempfile.TemporaryDirectory() as temp:
            folder = Path(temp)
            export("vi", day, folder)
            kit = json.loads((folder / "edition.json").read_text())
            cls.cards = kit["cards"]
            shown = [(folder / "index.html").read_text().replace(f"<h1>", "\n<h1>")]
            shown += strings(json.loads((folder / "checks.json").read_text()))
            for path in folder.glob("*.eml"):
                message = BytesParser(policy=policy.default).parsebytes(path.read_bytes())
                shown += [str(message["Subject"]), message.get_body(("plain",)).get_content()]
        content = [{k: r[k] for k in ("subject", "body")} for r in cls.rows]
        cls.texts = list(strings(cls.data)) + list(strings(cls.cards)) + list(strings(content)) + shown
        cls.names = [p["full_name"] for p in cls.data["contacts"] + cls.data["leads"]] + [c["name"] for c in cls.cards]
        cls.names += [s["display_name"] for s in cls.data["seats"]]

    def test_names_are_wholly_vietnamese_or_wholly_foreign(self):
        foreign = {f"{given} {family}" for given, family, _ in FOREIGN.values()}
        vietnamese = [name for name in self.names if name not in foreign]
        for name in vietnamese:
            family, middle, given = name.split()
            self.assertIn(family, FAMILIES)
            self.assertIn(given, GIVEN[IDENTITIES[name]["gender"]] + [IDENTITIES[name]["given"]])
            self.assertNotIn(name, PUBLIC_FIGURES)
        for name in foreign:
            self.assertFalse(set(name.split()) & {*FAMILIES, *GIVEN["m"], *GIVEN["f"]})
        self.assertGreater(len(vietnamese), 0.99 * len(self.names))

    def test_the_forecast_labels_follow_the_seeded_deals(self):
        for rate, first, second in ((25_000, "1.000.000.000", "1.500.000.000"), (20_000, "800.000.000", "1.200.000.000")):
            with mock.patch.dict(PER_EURO, VND=rate), tempfile.TemporaryDirectory() as directory:
                export("vi", date(2028, 2, 29), Path(directory))
                html = (Path(directory) / "index.html").read_text()
                self.assertIn(f"{first} đồng + {second} đồng", re.sub(r"<[^>]+>", "", html))

    def test_money_dates_companies_and_addresses_are_local(self):
        for text in self.texts:
            self.assertNotRegex(text, r"€|\bEUR\b|Co\., Ltd")
            # Record ids, file names and reserved addresses are not prose.
            self.assertNotRegex(re.sub(r'<h1>[^<]*·|href="[^"]*"', "", text), r"\b\d{4}-\d{2}-\d{2}\b")
            for domain in re.findall(r"@([A-Za-z0-9.-]+[a-z])", text):
                self.assertRegex(domain, r"(\.example|\.test)$")
        streets = {a["address"]["line1"].split(" ", 1)[1] for a in self.data["accounts"]}
        self.assertGreater(len(streets), 30)
        for company in self.data["accounts"]:
            self.assertEqual("Công ty TNHH " + company["display_name"], company["legal_name"])
            self.assertTrue(company["domain"].endswith(".example"))

    def test_wording(self):
        words = retired_words()
        self.assertGreater(len(words), 40)
        pattern = re.compile("|".join(rf"(?<![\w.]){re.escape(w)}(?![\w.])" for w in sorted(words)), re.I)
        for text in self.texts:
            self.assertNotRegex(re.sub(r"<[^>]*>|\S+@\S+|\S+\.(example|eml|pdf|txt|jpg)\b", "", text), pattern)
        written = "\n".join(self.texts)
        for sentence in (
            "Hai kỹ sư bên em cần đăng ký ra vào văn phòng.",
            "hồ sơ thẩm định mà không cần tên khách hàng được không?",
            "Dự kiến làm trong hai dịp cuối tuần.",
            "Chi phí hỗ trợ nằm ở dòng cuối của báo giá.",
        ):
            self.assertIn(sentence, written)

    def test_mail_greets_by_form_of_address_and_keeps_one_voice(self):
        greeted = 0
        for mail in (r for r in self.rows if r["kind"] == "email"):
            text = mail["body"]
            self.assertLessEqual(len(self_references(text)), 1, text)
            if not mail["outbound"]:
                continue
            kind = "lead" if "lead" in mail["links"] else "contact"
            name = self.data[kind + "s"][mail["links"][kind]]["full_name"]
            self.assertTrue(text.startswith(f"Chào {address('vi', name)},\n"), text)
            greeted += 1
        self.assertGreater(greeted, 2000)

    def test_tasks_and_chats_name_the_buyer_they_are_about(self):
        named = 0
        for row in (r for r in self.rows if r["kind"] in ("task", "message")):
            kind = next(k for k in ("lead", "contact") if k in row["links"])
            buyer = address("vi", self.data[kind + "s"][row["links"][kind]]["full_name"])
            text = row["body"] if row["kind"] == "message" else row["subject"] + " " + row["body"]
            for form in re.findall(r"\b(?:anh|chị) [A-ZĐ]\w+", text):
                self.assertEqual(buyer, form, text)
                named += 1
        self.assertGreater(named, 300)

    def test_repeated_questions_are_asked_in_several_ways(self):
        openings = Counter(
            r["body"].split("\n")[0]
            for r in self.rows
            if r["kind"] == "email" and not r["outbound"] and "contact" in r["links"]
        )
        access = [text for text in openings if re.search("đăng ký|vào|chuẩn bị|thẻ|bảo hộ|lắp đặt", text)]
        self.assertGreaterEqual(len(access), 6)
        self.assertGreater(len(openings), 100)

    def test_job_titles_are_positions(self):
        self.assertEqual(
            {"Trưởng dự án", "Trưởng phòng Thu mua", "Kỹ sư", "Giám đốc"},
            {c["title"] for c in self.data["contacts"]},
        )

    def test_mailboxes_are_plain_and_distinct(self):
        identities = self.data["contacts"] + self.data["leads"]
        for identity in identities:
            self.assertRegex(identity["email"], r"^[a-z]+\.[a-z]+@[a-z]+\.example$")
        self.assertEqual(["vu", "duc"], ascii_words("Vũ Đức"))


class Settings(unittest.TestCase):
    def test_language_and_currency_are_set_before_any_record(self):
        expected = dict(
            en=dict(base_language="en"),
            de=dict(base_language="de"),
            vi=dict(base_language="vi", base_currency="VND"),
        )

        class Written(Exception):
            pass

        for locale in LOCALES:
            calls = []
            seed = Seed.__new__(Seed)
            seed.keys = {}
            seed.save = seed.keys.__setitem__

            def request(path, body=None, method=None, calls=calls):
                calls.append((method, path, body))
                if path != "installation/settings":
                    raise Written

            seed.request = request
            with self.assertRaises(Written):
                seed.load(build(locale, date(2028, 2, 29)), "")
            self.assertEqual(("PATCH", "installation/settings", expected[locale]), calls[0])


if __name__ == "__main__":
    unittest.main()
