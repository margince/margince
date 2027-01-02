"""Sales context visible on the company and deal, independent of the AI review."""

from conversations import BRIEFINGS, QUESTIONS
from edition import LOCALES
from localize import text_date


def brief(data, deal):
    def tr(words):
        return words.split("|")[LOCALES.index(data["locale"])]

    i = deal["account"]
    company = data["accounts"][i]
    name = data["contacts"][i]["full_name"]
    if i == 40:
        text = tr(
            "Two inspection units including installation. Support is optional. Supply a dimensioned drawing.|Zwei Prüfeinheiten einschließlich Montage. Support ist optional. Eine bemaßte Zeichnung gehört zum Lieferumfang.|Hai thiết bị kiểm tra, đã gồm lắp đặt. Hỗ trợ là tùy chọn. Cần gửi kèm bản vẽ có kích thước."
        )
    elif 41 <= i <= 45:
        text = tr(BRIEFINGS[i - 41][1]).format(date=text_date(next_day(data["day"], i - 41), data["locale"]))
    elif i < 40 and deal["stage"] != "Won":
        text = data["stories"][i]["message"]
    else:
        text = tr(QUESTIONS[company["sector"]][0]).format(qty=4 + i * 7 % 53)
    return f"{name} · {company['address']['city']}\n{text}"


def next_day(day, offset):
    from datetime import date, timedelta

    return (date.fromisoformat(day) + timedelta(days=offset)).isoformat()


def allocations(data, index):
    deal = data["deals"][index]
    if index == 32:
        return [
            (0, 2 * data["products"][0]["unit_price_minor"]),
            (16, data["products"][16]["unit_price_minor"]),
        ]
    return [(data["accounts"][deal["account"]]["sector"], deal["amount_minor"])]


def populate(seed, data):
    for n, lead in enumerate(data["leads"]):
        key = f"linked{n}"
        if key in seed.keys or lead["group"] in ("dormant", "disqualified", "converted"):
            continue
        uid = seed.keys[f"lead{n}"]
        account = seed.keys["account" + str(lead["account"])]
        seed.request(f"leads/{uid}/link-company", dict(company_id=account))
        seed.save(key, True)
    for n, deal in enumerate(data["deals"]):
        key = f"portfolio{n}"
        if key in seed.keys:
            continue
        uid = seed.keys[f"deal{n}"]
        path = f"deals/{uid}"
        existing = seed.request(path)
        expansion = deal["account"] in range(3, 40, 5) and deal["stage"] != "Won"
        if not existing.get("description"):
            seed.request(
                path,
                dict(
                    description=brief(data, deal),
                    commercial_motion="expansion" if expansion else "new_business",
                ),
                "PATCH",
                existing["version"],
            )
        products = seed.request(path + "/products")
        if not products["data"]:
            lines = [
                dict(product_id=seed.keys[f"product{p}"], amount_minor=value)
                for p, value in allocations(data, n)
            ]
            seed.request(path + "/products", dict(expected_tag=products["tag"], products=lines), "PUT")
        stakeholders(seed, uid, deal)
        seed.save(key, True)


def stakeholders(seed, uid, deal):
    existing = {r["contact_id"]: r for r in seed.request(f"deals/{uid}/stakeholders")["data"]}
    account = deal["account"]
    roles = [(account, "champion")]
    # The silent accounts intentionally have no confirmed decision maker.
    if account not in range(1, 40, 5):
        roles.append((350 + account, "economic_buyer"))
    for contact_index, role in roles:
        contact = seed.keys[f"contact{contact_index}"]
        row = existing.get(contact)
        if not row:
            seed.request(
                "relationships",
                dict(kind="deal_stakeholder", source="api", contact_id=contact, deal_id=uid, role=role),
            )
        elif not row.get("role"):
            seed.request("relationships/" + row["id"], dict(role=role), "PATCH", row["version"])


def customer_words(seed, data):
    from history import history

    # A rep records the buyer's own words. No extraction result or model
    # attribution is supplied, and every quote opens its source activity.
    for event in history(data):
        contact_index = event["links"].get("contact")
        if event["kind"] != "email" or event["outbound"] or contact_index is None:
            continue
        key = f"priority{contact_index}"
        if key in seed.keys or event["index"] in (1, 2, 3, 4, 5):
            continue
        quote = event["body"].split("\n")[0]
        kind = "priority"
        if event["index"] == 6 or (contact_index < 40 and contact_index % 5 == 4):
            kind = "decision_process"
        elif contact_index < 40 and contact_index % 5 == 2 and event["index"] < 48:
            kind = "decision"
        elif "deal" in event["links"] and data["deals"][event["links"]["deal"]]["stage"] in ("Won", "Lost"):
            kind = "decision" if contact_index < 350 else "priority"
        source = seed.keys["email" + str(event["index"])]
        seed.create(
            key,
            "contacts/" + seed.keys[f"contact{contact_index}"] + "/claims",
            dict(kind=kind, body=quote, source_activity_id=source, source_quote=quote),
        )
