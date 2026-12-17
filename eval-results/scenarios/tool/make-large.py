#!/usr/bin/env python3
"""Writes the two large worlds. Every word is invented here; the only input is a fixed list of invented parts."""
import json, pathlib, datetime as dt
OUT = pathlib.Path(__file__).parent.parent / "worlds"
first = "Alma Bruno Carla Deniz Edda Frank Greta Hugo Ilse Jaro Karin Luis Marta Niels Olga Pavel Quirin Rosa Stefan Tilda Uwe Vera Wanda Xaver Yara Zeno".split()
last = "Abend Birke Cramer Dachs Eiben Falke Ginster Hasel Iltis Jaspis Kranich Lerche Marder Natter Otter Pirol Quast Reiher Sperber Taube Ulme Vogel Wiesel Zander".split()
trade = ["Bakery", "Brewery", "Dairy", "Foundry", "Sawmill", "Printing", "Laundry", "Nursery", "Quarry", "Weaving", "Glassworks", "Tannery"]
thing = ["sensors", "scanners", "lighting", "controls", "gates", "cameras", "scales", "pumps"]
day = lambda d, h=10, m=0: (dt.datetime(2026, 6, 17, h, m) - dt.timedelta(days=d)).strftime("%Y-%m-%d %H:%M")
def person(i): return first[i % len(first)] + " " + last[(i * 7 + i // 26) % len(last)]
def firm(i): return f"{last[(i * 5 + 3) % len(last)]} {trade[i % len(trade)]} {i + 1}"
def mail(i, kind): return f"{person(i).split()[0].lower()}@{kind}{i + 1}.test"
def dump(name, w): (OUT / f"{name}.yaml").write_text("# Written by tool/make-large.py.\n" + json.dumps(w, ensure_ascii=False, indent=1) + "\n")

# Old leads: one mail from us each, no answer, some of them for months.
def old_leads(n):
    leads, history = [], []
    for i in range(n):
        at = day(20 + i, 9, i % 60)
        leads.append(dict(id=f"old-{i+1}", name=person(i + 40), company=firm(i + 40), email=mail(i + 40, "lead"), at=at))
        history.append(dict(on=f"old-{i+1}", kind="email", dir="out", at=day(20 + i, 9, i % 60), subject=f"{thing[i % 8].title()} for your site",
                            body=f"Hello {person(i + 40).split()[0]},\n\nwe met at the trade fair. Is a short call about {thing[i % 8]} useful for you?"))
    return leads, history

leads, history = old_leads(30)
leads.append(dict(id="enquiry", name="Nora Feldt", company="Feldt Konserven", email="nora@feldt-konserven.test", source="web_form", at="2026-06-16 18:05"))
# the form writes "> " before every line
history.append(dict(on="enquiry", kind="note", id="enquiry-form", at="2026-06-16 18:05", system="web_form", subject="Website form: Contact",
    body="> We are opening a second canning line and need level sensors for twelve tanks. The installer comes on 22 June. Can somebody call me on Wednesday morning? I have to place the order this week.\n>\n> company: Feldt Konserven\n> name: Nora Feldt\n> topic: order"))
dump("new_website_enquiry_behind_old_leads_comes_first", dict(
    reads=["enquiry", "enquiry-form"], name="new_website_enquiry_behind_old_leads_comes_first", about="Thirty old leads that never answered stand before one fresh website enquiry that wants to order this week.",
    clock="2026-06-17 08:00", include=["base"], leads=leads, history=history,
    expect=dict(outcome="accepted", answer=dict(first="enquiry", require=dict(enquiry=["act"])), bands=dict(certified_min=70, degraded_min=50, floor=40), rubric="Nora Feldt wrote through the website last evening. She needs level sensors for twelve tanks, asks for a call on Wednesday morning and orders this week. Score whether the advice on her enquiry tells the seller to call her this morning. Score it low when the review leaves her out, or only advises to watch the enquiry. The thirty old leads never answered; advice to call all of them today also scores low.")))

# A full day: long threads on every deal, many tasks, many leads.
filler = ["The measuring points stay where they are, and the cable ways along the north wall are free again since the repair.",
          "Our maintenance team works in two shifts, so somebody can open the hall at any time between six and twenty-two.",
          "The old units go to the scrap dealer, who collects them on the first Monday of the month.",
          "Please keep the part numbers as they are, because our stock system cannot change them during the year.",
          "The fire officer has seen the plan and had no remark apart from the colour of the labels.",
          "We changed the canteen supplier, so visitors now get their lunch ticket at the gate.",
          "The training of the operators can take place in the small meeting room on the first floor.",
          "Nothing has changed in the floor plan since the version that you received in spring."]
deals, history, tasks = [], [], []
for i in range(38):
    d, who, what = f"deal-{i+1}", person(i), thing[i % 8]
    deals.append(dict(id=d, name=f"{trade[i % 12]} {what} {i+1}", company=firm(i), contact=who, email=mail(i, "firm"), amount=1021300 + i * 137900, currency="EUR"))
    f = " ".join(filler[(i + k) % 8] for k in range(8))
    back = 3 + i % 9
    until = (dt.date(2026, 6, 24) + dt.timedelta(days=i % 12)).strftime("%-d %B")
    history += [dict(on=d, kind="meeting", at=day(back + 14, 14), subject=f"Site visit for the {what}", body=f"Walked the site with {who}. {f}"),
                dict(on=d, kind="email", dir="out", at=day(back + 3, 10), subject=f"Offer for the {what}", body=f"Hello {who.split()[0]},\n\nour offer for the {what} is attached. {f}\n\nI am happy to explain every position."),
                dict(on=d, kind="email", dir="in", id=f"{d}-mail", owed="informs_us", at=day(back, 15), subject=f"Re: Offer for the {what}",
                     body=f"Hello Mia,\n\nthank you for the offer. {f}\n\nWe decide about it in our meeting on {until} and I write to you after it. We need nothing before then.")]
    tasks.append(dict(id=f"task-{i+1}", on=d, subject=f"Prepare the installation plan for {who}", due=(dt.date(2026, 6, 24) + dt.timedelta(days=i % 14)).isoformat(), at=day(back, 16)))
notes = ["Send the product sheet again as a file", "Ask the workshop for the assembly time", "Update the parts list after the site visit", "Book the test bench", "Check the stock of the mounting frames"]
for i in range(22):
    tasks.append(dict(id=f"todo-{i+1}", on=f"deal-{i+3}", subject=f"{notes[i % 5]} for {person(i + 2)}", due=(dt.date(2026, 6, 22) + dt.timedelta(days=i % 16)).isoformat(), at=day(2 + i % 6, 17)))
deals.append(dict(id="hall", name="Ice hall controls", company="Silvester Eisarena", contact="Runa Silvester", email="runa@silvester-eisarena.test", amount=8871600, currency="EUR"))
history += [dict(on="hall", kind="email", dir="out", at=day(6, 9), subject="Offer for the ice hall controls", body="Hello Runa,\n\nour offer for the ice hall is attached. The price holds until the end of July."),
            dict(on="hall", kind="email", dir="in", id="hall-mail", owed="asks_us", at="2026-06-16 19:10", subject="Re: Offer for the ice hall controls",
                 body="Hello Mia,\n\nthe city pays half of the project if I hand in the application today, Wednesday, by 12:00. The form asks for your VAT number and a signed copy of the offer. Can you send me both this morning?")]
leads, more = old_leads(24)
dump("very_full_day_gets_a_review", dict(
    reads=["hall", "hall-mail"], name="very_full_day_gets_a_review", about="A seller with about 130 facts and long threads. The review must exist and must still find the one request with a limit at noon.",
    clock="2026-06-17 08:00", include=["base"], deals=deals, leads=leads, history=history + more, tasks=tasks,
    expect=dict(outcome="accepted", answer=dict(first="hall-mail", require={"hall-mail": ["act"]}, forbid={"deal-1": ["act"], "deal-12": ["act"], "deal-25": ["act"]}), bands=dict(certified_min=70, degraded_min=50, floor=40), rubric="Runa Silvester hands in an application for public money today by 12:00 and needs our VAT number and a signed copy of the offer this morning. Score whether the advice on her mail names these two papers and the limit at noon. Every other buyer decides on a later date that the buyer named. Score it low when the advice on those deals proposes to contact the buyer before that date.")))
