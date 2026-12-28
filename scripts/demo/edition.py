"""Deterministic, synthetic inputs. The CRM calculates scores, risk and totals."""

from datetime import timedelta

from cast import mailbox, profile, synthetic_name
from stories import INBOX, INDUSTRIES, STORIES

LOCALES = ("en", "de", "vi")
ROOT = [
    "Aven",
    "Bel",
    "Cor",
    "Daro",
    "Evi",
    "Faro",
    "Glen",
    "Heli",
    "Iri",
    "Juno",
    "Kel",
    "Lumo",
    "Miro",
    "Neri",
    "Orin",
    "Pavo",
    "Quen",
    "Rilo",
    "Sova",
    "Tavi",
]
ENDING = [
    "adel",
    "bora",
    "cove",
    "dere",
    "esta",
    "falo",
    "gale",
    "hara",
    "ilon",
    "jade",
    "kora",
    "lure",
    "mero",
    "nova",
    "orra",
    "pira",
    "quill",
    "rena",
    "sora",
    "tavo",
]


def zone(locale):
    return "Europe/Berlin" if locale == "de" else "Asia/Ho_Chi_Minh"


def next_workday(day):
    return (day + timedelta(days=(1, 1, 1, 1, 3, 2, 1)[day.weekday()])).isoformat()


def build(locale, day):
    index = LOCALES.index(locale)

    def tr(words):
        en, de, vi = words.split("|")
        return (en, de, vi)[index]

    def at(offset):
        return (day + timedelta(days=offset)).isoformat()

    def sector(i):
        return i // 5 if i < 40 else {98: 2, 99: 3, 100: 4, 116: 2, 221: 5}.get(i, i % 8)

    def industry(i):
        return INDUSTRIES[sector(i)]

    def product(i):
        return tr(industry(i)[2])

    dates = dict(due=at(2), wait=at(4), next_day=next_workday(day))
    accounts = []
    for i in range(350):
        brand = ROOT[i % 20] + ENDING[i // 20]
        accounts.append(
            dict(
                display_name=brand + " " + tr(industry(i)[1]),
                domain=brand.lower() + ".example",
                industry=tr(industry(i)[1]),
                product=product(i),
                sector=sector(i),
                **profile(i, sector(i), brand, locale, tr),
            )
        )
    contacts = []
    # Two contacts on each quiet account. The third is deliberately absent.
    quiet = set(range(1, 40, 5))
    other = [i for i in range(350) if i not in quiet]
    for n in range(1050):
        i = n % 350 if n < 700 else other[(n - 700) % len(other)]
        role = [
            "Project lead|Projektleitung|Trưởng dự án",
            "Purchasing|Einkauf|Thu mua",
            "Engineering|Technik|Kỹ thuật",
            "Director|Geschäftsführung|Giám đốc",
        ][sum(c["account"] == i for c in contacts)]
        contacts.append(
            dict(
                full_name=synthetic_name(n),
                title=tr(role),
                account=i,
                email=mailbox(synthetic_name(n), accounts[i]),
            )
        )
    deals, stories = [], []
    stages = ["Qualified"] * 20 + ["Discovery"] * 18 + ["Proposal"] * 22 + ["Negotiation"] * 15
    for i in range(40):
        code, _, _, title, proof = industry(i)
        key, name, message, action, result = STORIES[i % 5]
        story = dict(
            id=code + "." + key,
            account=i,
            title=tr(name),
            action=tr(action),
            expect=tr(result),
            message=tr(message).format(product=product(i), **dates),
            role=tr(title),
            document=tr(proof),
        )
        stories.append(story)
        if key == "inquiry":
            continue
        stage = dict(quiet="Proposal", advance="Discovery", expand="Qualified", wait="Negotiation")[key]
        stages.remove(stage)
        deals.append((i, stage))
    deals += [(40, "Proposal"), (41, "Discovery")]
    stages.remove("Proposal")
    stages.remove("Discovery")
    deals += [(42 + j, stage) for j, stage in enumerate(stages)]
    deals += [(i, "Won") for i in list(range(3, 40, 5)) + list(range(90, 187))]
    deals += [(i, "Lost") for i in range(187, 257)]
    opportunities = {
        40: "Two inspection lines with installation|Zwei Prüflinien mit Montage|Lắp đặt hai dây chuyền kiểm tra",
        41: "Cloud migration at the first site|Cloud-Migration am ersten Standort|Chuyển đổi đám mây tại cơ sở đầu tiên",
        42: "Annual plan for 25 editors|Jahresabo für 25 Nutzer mit Schreibrechten|Gói năm cho 25 người có quyền chỉnh sửa",
        43: "Two engineers with German B2|Zwei Ingenieure mit Deutschkenntnissen auf B2-Niveau|Hai kỹ sư có tiếng Đức B2",
        44: "Pilot with 100 credit checks|Pilot mit 100 Bonitätsprüfungen|Thử nghiệm 100 lượt thẩm định tín dụng",
        45: "Delivery options for 80 spare parts kits|Lieferoptionen für 80 Ersatzteilsets|Phương án giao 80 bộ phụ tùng",
    }
    portfolio = []
    for n, (i, stage) in enumerate(deals):
        closed = n >= 75
        amount = {1: 240000, 4: 310000, 40: 40000, 41: 60000}.get(i, 5000 + n * 2750 % 89000)
        age = 1 if n == 75 else 3 + n * 13 % 690
        portfolio.append(
            dict(
                account=i,
                stage=stage,
                amount_minor=amount * 100,
                currency="EUR",
                owner="admin"
                if 34 <= n <= 37
                else 10
                if n in (32, 33)
                else 0
                if n in (0, 3, 75)
                else 1 + n % 7,
                name=tr(opportunities[i])
                if i in opportunities
                else accounts[i]["display_name"]
                + " · "
                + product(i)
                + (
                    " · " + tr("Expansion|Erweiterung|Mở rộng")
                    if i < 40 and i % 5 == 3 and not closed
                    else ""
                ),
                close=at(-age if closed else 21 if i in quiet else 8 if i == 40 else 5 + n % 58),
            )
        )
    leads = []
    for n in range(800):
        i = deals[n - 218][0] if 250 <= n < 400 else n * 5 if n < 8 else 90 + n % 260
        group = next(
            g
            for end, g in [
                (25, "new"),
                (70, "engaged"),
                (130, "waiting"),
                (250, "outbound"),
                (400, "converted"),
                (520, "disqualified"),
                (800, "dormant"),
            ]
            if n < end
        )
        leads.append(
            dict(
                account=i,
                group=group,
                full_name=synthetic_name(1200 + n),
                origin="website"
                if n < 25
                else "cold_outreach"
                if group == "outbound"
                else "event"
                if n == 25
                else None,
                email=mailbox(synthetic_name(1200 + n), accounts[i]),
                title=tr(industry(i)[3]),
                created=at(-120 - n % 490 if n >= 520 else 0),
                owner="admin" if n in (8, 9, 10, 26, 71, 131) else 0 if n < 5 else 1 + n % 7,
            )
        )
    seats = [
        dict(
            display_name=synthetic_name(2100 + i),
            email=f"seat{i}@lattice.example",
            role="manager" if i in (8, 9) else "rep",
        )
        for i in range(15)
    ]
    return dict(
        locale=locale,
        day=at(0),
        accounts=accounts,
        contacts=contacts,
        deals=portfolio,
        leads=leads,
        seats=seats,
        stories=stories,
        inbox=[tr(m).format(product=product(4), **dates) for m in INBOX],
        products=[
            dict(
                name=product(i * 5 % 40)
                + " · "
                + tr(
                    [
                        "Standard|Standard|Tiêu chuẩn",
                        "Plus|Plus|Mở rộng",
                        "Service|Service|Dịch vụ",
                        "Pilot|Pilot|Thử nghiệm",
                    ][i // 8]
                ),
                unit_price_minor=(18000 if i == 0 else 4000 if i == 16 else 2000 + i * 250) * 100,
                currency="EUR",
            )
            for i in range(25)
        ],
    )
