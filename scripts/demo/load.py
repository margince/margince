"""Write a fresh edition through a loopback development API, one request at a time."""

import http.client
import json
import sys
import time
from datetime import timedelta
from pathlib import Path
from urllib.parse import parse_qs

from edition import build, zone
from localize import CURRENCY
from identities import first_last
from mail import addresses, seller_seat, timestamp
from portfolio import customer_words, populate


class Seed:
    def __init__(self, port, session, locale, folder, day):
        self.day = day
        self.conn = http.client.HTTPConnection("127.0.0.1", int(port), timeout=60)
        self.conn.request("GET", "/readyz")
        if b"ai: fake" not in self.conn.getresponse().read().splitlines():
            raise SystemExit("Offline AI required")
        self.headers = {"Content-Type": "application/json", "Cookie": "crm_session=" + session}
        me = self.request("me")
        if not (
            me["non_production"] and me["data_reset_available"] and me["user"]["email"] == "admin@demo.test"
        ):
            raise SystemExit("Requires a disposable dev stack")
        if self.request("connectors")["data"]:
            raise SystemExit("Disconnect external sources first")
        stamp = [locale, self.day.isoformat(), me["user"]["id"], "correspondence-v3"]
        self.path = folder / "records.jsonl"
        self.keys = {}
        if self.path.exists():
            for line in self.path.read_text().splitlines():
                k, v = json.loads(line)
                self.keys[k] = v
            if self.keys.get("edition") != stamp:
                raise SystemExit("Start a fresh stack for a different date or edition")
            if "account0" in self.keys:
                if (
                    self.request("companies/" + self.keys["account0"])["display_name"]
                    != build(locale, self.day)["accounts"][0]["display_name"]
                ):
                    raise SystemExit("Edition no longer present")
        else:
            for endpoint in ("companies", "contacts", "deals", "leads", "activities"):
                if self.request(endpoint + "?limit=1")["data"]:
                    raise SystemExit("Refusing nonempty stack: " + endpoint)
            folder.mkdir(parents=True, exist_ok=True)
            self.save("edition", stamp)

    def owner(self, seat):
        return self.keys["edition"][2] if seat == "admin" else self.keys[f"seat{seat}"]

    def request(self, path, body=None, method=None, version=None, optional=False):
        headers = self.headers.copy()
        if version is not None:
            headers["If-Match"] = str(version)
        self.conn.request(
            method or ("POST" if body is not None else "GET"),
            "/v1/" + path,
            json.dumps(body) if body is not None else None,
            headers,
        )
        response = self.conn.getresponse()
        raw = response.read()
        if optional and response.status == 404:
            return {}
        if path == "auth/login" and response.status == 200:
            self.headers["Cookie"] = response.getheader("Set-Cookie").split(";")[0]
        if response.status >= 400:
            raise ValueError(path, response.status, raw[:500])
        return json.loads(raw or "{}")

    def save(self, key, value):
        with self.path.open("a") as log:
            log.write(json.dumps([key, value]) + "\n")
        self.keys[key] = value
        return value

    def create(self, key, path, body):
        if key in self.keys:
            return self.keys[key]
        try:
            return self.save(key, self.request(path, body)["id"])
        except Exception as exc:
            raise RuntimeError(key) from exc

    def settings(self, locale):
        # Shared AI text takes the base language from its first run, and the currency
        # locks once money has been converted against it.
        if "settings" in self.keys:
            return
        change = dict(base_language=locale)
        if CURRENCY[locale] != "EUR":
            change["base_currency"] = CURRENCY[locale]
        self.request("installation/settings", change, "PATCH")
        self.save("settings", True)

    def load(self, data, password):
        k = self.keys
        self.settings(data["locale"])
        if "profile" not in k:
            self.request(
                "company",
                dict(
                    display_name="Lattice Vale",
                    legal_name="Lattice Vale",
                    industry="Services",
                    website="lattice.example",
                    offer_summary="Industrial services and software",
                    icp="Manufacturers with several plants",
                ),
                "PUT",
            )
            self.request("capture/settings", dict(auto_enrich=False), "PATCH")
            self.save("profile", True)
        for n, seat in enumerate(data["seats"]):
            uid = self.create(f"seat{n}", "users", seat)
            if "active" + str(n) not in k:
                url = self.request(f"users/{uid}/password-link", {})["set_password_url"]
                token = parse_qs(url.split("?", 1)[1])["token"][0]
                self.request("auth/reset-password", dict(token=token, new_password=password))
                self.save("active" + str(n), True)
        print("Seats ready", flush=True)
        for n, a in enumerate(data["accounts"]):
            self.create(
                f"account{n}",
                "companies",
                dict(
                    display_name=a["display_name"],
                    industry=a["code"],
                    legal_name=a["legal_name"],
                    size_band=a["size_band"],
                    description=a["description"],
                    email="info@" + a["domain"],
                    address=a["address"],
                    owner_id=k[f"seat{n % 8}"],
                    domains=[dict(domain=a["domain"], is_primary=True)],
                    source="api",
                ),
            )
            for category, field, value in a["facts"]:
                self.create(
                    f"account{n}-{field}",
                    "companies/" + k[f"account{n}"] + "/facts",
                    dict(category=category, field=field, value=value),
                )
        print("Companies ready", flush=True)
        # Connecting accounting requires a recent sign-in. Importing history can take longer.
        self.finance()
        for n, c in enumerate(data["contacts"]):
            self.create(
                f"contact{n}",
                "contacts",
                dict(
                    full_name=c["full_name"],
                    title=c["title"],
                    first_name=first_last(data["locale"], c["full_name"])[0],
                    last_name=first_last(data["locale"], c["full_name"])[1],
                    owner_id=k[f"seat{c['account'] % 8}"],
                    company_id=k["account" + str(c["account"])],
                    emails=[dict(email=c["email"], is_primary=True)],
                    phones=[dict(phone="+12025550141", is_primary=True)] if n == 41 else [],
                    source="api",
                ),
            )
        print("Contacts ready", flush=True)
        for n, p in enumerate(data["products"]):
            self.create("product" + str(n), "products", dict(p, source="api"))
        self.prepare_seats(data, password)
        self.deals(data)
        self.import_leads(data)
        self.promoted_names(data)
        populate(self, data)
        self.deals(data, True)
        self.configure(data)
        self.commercial(data)
        self.activities(data, leads=False)
        customer_words(self, data)

    def deals(self, data, close=False):
        k = self.keys
        pipe = next(p for p in self.request("pipelines")["data"] if p["is_default"])
        stages = {s["name"]: s["id"] for s in pipe["stages"]}
        for n, d in enumerate(data["deals"]):
            terminal = d["stage"] in ("Won", "Lost")
            body = dict(
                name=d["name"],
                company_id=k["account" + str(d["account"])],
                owner_id=self.owner(d["owner"]),
                pipeline_id=pipe["id"],
                stage_id=stages["Proposal" if terminal else d["stage"]],
                currency=d["currency"],
                amount_minor=d["amount_minor"],
                source="api",
            )
            if not terminal:
                body["expected_close_date"] = d["close"]
            uid = self.create(f"deal{n}", "deals", body)
            if close and terminal and f"closed{n}" not in k:
                path = "deals/" + uid
                deal = self.request(path)
                if deal["status"] == "open":
                    change = dict(to_stage_id=stages[d["stage"]], status=d["stage"].lower())
                    if d["stage"] == "Won":
                        change.update(won_without_contract_reason="purchase_order")
                    else:
                        change.update(lost_reason="Budget")
                    self.request(path + "/advance", change, version=deal["version"])
                    deal = self.request(path)
                self.request(path + "/close-day", dict(closed_on=d["close"]), version=deal["version"])
                self.save(f"closed{n}", True)
        print("Deals ready", flush=True)

    def import_leads(self, data):
        if "leads_ready" in self.keys:
            return
        # Re-enabling sets the event cutoff so delayed lead.created deliveries
        # cannot turn historical imports into today's follow-ups.
        if "lead_rule" not in self.keys:
            rules = self.request("automations")["data"]
            (rule,) = [r for r in rules if r["key"] == "route_lead"]
            self.save("lead_rule", rule["id"] if rule["status"] == "enabled" else None)
        uid = self.keys["lead_rule"]
        if uid:
            path = "automations/" + uid
            rule = self.request(path)
            if rule["status"] == "enabled":
                rule = self.request(path, dict(status="paused"), "PATCH", rule["version"])
        try:
            self.leads(data)
        finally:
            self.conn.close()
            if uid:
                self.request(path, dict(status="enabled"), "PATCH", rule["version"])
        self.save("leads_ready", True)

    def leads(self, data):
        reason = self.request("lead-disqualify-reasons")["data"][0]["id"]
        for n, l in enumerate(data["leads"]):
            group = l["group"]
            status = {"waiting": "contacted", "engaged": "engaged", "disqualified": "new"}.get(group, "new")
            body = dict(
                full_name=l["full_name"],
                email=l["email"],
                title=l["title"],
                industry=data["accounts"][l["account"]]["code"],
                source_system="edition",
                source_id=f"lead{n}",
                company_name=data["accounts"][l["account"]]["display_name"],
                owner_id=self.owner(l["owner"]),
                source="import" if group == "dormant" else "api",
                status=status,
                origin=l["origin"],
            )
            self.create(f"lead{n}", "leads", body)
        self.activities(data, leads=True)
        for n, l in enumerate(data["leads"]):
            group = l["group"]
            uid = self.keys[f"lead{n}"]
            if group == "disqualified" and f"rejected{n}" not in self.keys:
                self.request("leads/" + uid, dict(reason_id=reason), "DELETE")
                self.save(f"rejected{n}", True)
            if group == "converted" and f"qualified{n}" not in self.keys:
                promoted = self.request(
                    "leads/" + uid + "/promote",
                    dict(
                        trigger="human_qualify",
                        evidence=dict(note="Discovery"),
                        existing_deal_id=self.keys["deal" + str(n - 218)],
                    ),
                )
                self.save(f"qualified{n}", promoted["contact"]["id"])
        print("Leads ready", flush=True)

    def promoted_names(self, data):
        # Lead promotion carries the full name, but the greeting and directory
        # also need the individual name fields.
        converted = ((n, lead) for n, lead in enumerate(data["leads"]) if lead["group"] == "converted")
        for slot, (n, lead) in enumerate(converted, len(data["contacts"])):
            key = f"contact{slot}"
            if key in self.keys:
                continue
            uid = self.keys[f"qualified{n}"]
            path = "contacts/" + uid
            contact = self.request(path)
            first, last = first_last(data["locale"], lead["full_name"])
            if contact["full_name"] != lead["full_name"]:
                raise ValueError("Promotion linked a different contact")
            self.request(path, dict(first_name=first, last_name=last), "PATCH", contact["version"])
            self.save(key, uid)

    def activities(self, data, *, leads):
        from history import history

        for event in history(data):
            if ("lead" in event["links"]) != leads:
                continue
            kind, n = event["kind"], event["index"]
            key = kind + str(n)
            if key + "ready" in self.keys:
                continue
            body = dict(
                kind=kind,
                source="api",
                source_system="edition",
                source_id=key,
                links=[
                    dict(entity_type=entity, entity_id=self.keys[entity + str(index)])
                    for entity, index in event["links"].items()
                ],
                subject=event["subject"],
                body=event["body"],
            )
            # Otherwise the importer is a participant in every seller’s conversation.
            if kind != "task":
                body["source_author_id"] = self.owner(seller_seat(data, event))
            stamp = timestamp(data, event).isoformat()
            if kind == "task":
                body.update(
                    due_at=stamp,
                    task_type=event.get("task_type", "do"),
                    assignee_id=self.owner(event.get("assignee", n % 8)),
                )
            else:
                body.update(occurred_at=stamp)
            if kind in ("call", "message", "email"):
                body.update(direction="outbound" if event["outbound"] else "inbound")
            if kind == "email":
                sender, to = addresses(data, event)
                recipients = [to]
                if n == 9:
                    recipients.append(data["contacts"][351]["email"])
                thread = event.get("thread", n)
                body.update(
                    participants={"from": sender, "to": recipients},
                    rfc_message_id=f"<m{n}@lattice.example>",
                    thread_key=f"<m{thread}@lattice.example>",
                )
            if kind == "call":
                body.update(call_outcome="reached")
            if kind == "meeting":
                body.update(meeting_status="booked" if 8 <= n < 12 else "held", duration_seconds=1800)
                if 12 <= n < 92:
                    body.update(source_system="transcript")
            if kind == "message":
                body.update(channel_provider="openchannel")
            uid = self.create(key, "activities", body)
            if event.get("completed"):
                self.request("activities/" + uid, dict(is_done=True), "PATCH")
            self.save(key + "ready", True)
            if n % 500 == 0:
                print(key, flush=True)

    def prepare_seats(self, data, password):
        admin = self.headers.copy()
        for i, seat in enumerate([None] + data["seats"]):
            key = f"setup{i}"
            if key in self.keys:
                continue
            if seat:
                self.headers = {"Content-Type": "application/json"}
                self.request("auth/login", dict(email=seat["email"], password=password))
            locale = data["locale"]
            self.request("me/locale", dict(locale=locale), "PUT")
            self.request("me/timezone", dict(timezone=zone(locale), source="chosen"), "PUT")
            if i != 15:
                state = self.request("onboarding/state", optional=True)
                if not state:
                    self.request(
                        "onboarding/state",
                        dict(
                            expected_version=0,
                            step="complete",
                            source_mode=None,
                            company_draft={},
                            selected_fact_keys=[],
                            voice_skipped=True,
                            connect_skipped=True,
                        ),
                        "PUT",
                    )
            if seat:
                self.request("auth/logout", {})
                self.headers = admin
            self.save(key, True)

    def configure(self, data):
        if "configured" in self.keys:
            return

        for n, pct in [(32, 40), (33, 70)]:
            path = "deals/" + self.keys[f"deal{n}"]
            self.request(
                path,
                dict(win_probability=pct),
                "PATCH",
                self.request(path)["version"],
            )
        self.save("configured", True)

    def finance(self):
        source = self.request("finance/source")
        if "connection" not in source:
            self.request("finance/source", dict(provider="offline_demo"), "PUT")
        elif source["connection"]["provider"] != "offline_demo":
            raise SystemExit("Unexpected accounting source")
        deadline = time.monotonic() + 180
        while not self.request("finance/source/customers")["data"]:
            if time.monotonic() > deadline:
                raise SystemExit("No offline customers. Check the worker and resume.")
            time.sleep(2)
        for n in range(1, 8):
            key = "ledger" + str(n)
            if key not in self.keys:
                self.request(
                    f"finance/source/customers/DEMO-{n:04}/link",
                    dict(company_id=self.keys[f"account{n + 90}"]),
                    "PUT",
                )
                self.save(key, True)
        self.request("finance/source/sync", {})

    def upload(self, folder):
        from uuid import uuid4

        for i in range(350):
            key = f"document{i}"
            if key in self.keys:
                continue
            boundary = uuid4().hex
            entity, uid = ("deal", self.keys["deal32"]) if i == 40 else ("company", self.keys[f"account{i}"])
            prefix = "".join(
                f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"\r\n\r\n{value}\r\n'
                for name, value in [("entity_type", entity), ("entity_id", uid)]
            )
            prefix += f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="record-{i}.pdf"\r\nContent-Type: application/pdf\r\n\r\n'
            body = (
                prefix.encode()
                + (folder / "documents" / f"{i}.pdf").read_bytes()
                + f"\r\n--{boundary}--\r\n".encode()
            )
            headers = {**self.headers, "Content-Type": "multipart/form-data; boundary=" + boundary}
            self.conn.request("POST", "/v1/attachments", body, headers)
            response = self.conn.getresponse()
            raw = response.read()
            if response.status not in (200, 201):
                raise ValueError(response.status, raw[:280])
            self.save(key, json.loads(raw)["id"])

    def commercial(self, data):
        k = self.keys
        for n in range(45):
            i = data["deals"][75 + n]["account"]
            self.create(
                f"project{n}",
                "projects",
                dict(
                    name=data["accounts"][i]["display_name"],
                    company_id=k[f"account{i}"],
                    deal_id=k[f"deal{75 + n}"],
                    source="api",
                ),
            )
        for n in range(65):
            d = data["deals"][75 + n]
            self.create(
                f"contract{n}",
                "contracts",
                dict(
                    title=d["name"],
                    company_id=k["account" + str(d["account"])],
                    deal_id=k[f"deal{75 + n}"],
                    value_minor=d["amount_minor"],
                    currency=d["currency"],
                    starts_on=d["close"],
                ),
            )
        for n in range(120):
            d = data["deals"][n]
            lines = [dict(description=d["name"], quantity=1, unit_price_minor=d["amount_minor"])]
            if n == 32:
                lines = [
                    dict(product_id=k["product0"], quantity=2),
                    dict(product_id=k["product16"], quantity=1),
                ]
            self.create(
                "offer" + str(n),
                "deals/" + k[f"deal{n}"] + "/offers",
                dict(
                    currency=d["currency"],
                    source="api",
                    buyer_company_id=k["account" + str(d["account"])],
                    language=data["locale"],
                    line_items=lines,
                    valid_until=(self.day + timedelta(days=15)).isoformat(),
                ),
            )
        rooms = [n for n in range(75) if n % 4 != 0][:30]
        for n in rooms:
            self.create(
                "room" + str(n),
                "deal-rooms",
                dict(deal_id=k[f"deal{n}"], title=data["deals"][n]["name"], source="api"),
            )
        print("Commercial records ready", flush=True)


def main():
    import subprocess
    from datetime import datetime
    from zoneinfo import ZoneInfo

    from export import export

    port, locale, web = sys.argv[1:]
    folder = Path.cwd()
    day = datetime.now(ZoneInfo(zone(locale))).date()
    seed = Seed(port, input(), locale, folder, day)
    seed.conn.close()
    password = input()
    (folder / "verified.json").unlink(missing_ok=True)
    export(locale, day, folder)
    subprocess.run(["node", str(Path(__file__).with_name("assets.mjs"))], check=True)
    seed.load(build(locale, day), password)
    seed.upload(folder)
    export(locale, day, folder, web, seed.keys)
    (folder / "anchor").write_text(day.isoformat())


if __name__ == "__main__":
    main()
