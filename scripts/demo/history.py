"""Activity evidence for the daily edition and its background accounts."""

from datetime import date, timedelta

from edition import LOCALES
from work import WORK

COUNTS = {"email": 6000, "message": 800, "meeting": 450, "call": 250, "task": 700 + len(WORK), "note": 600}

SUBJECTS = {
    "meeting": "Review scope|Umfang besprechen|Thảo luận phạm vi",
    "email": "Delivery schedule|Lieferplan|Lịch giao hàng",
    "message": "Site access|Zutritt|Quyền vào cơ sở",
    "task": "Confirm delivery|Lieferung bestätigen|Xác nhận giao hàng",
    "call": "Review the trial|Test besprechen|Trao đổi thử nghiệm",
    "note": "Procurement review|Einkaufsprüfung|Đánh giá mua hàng",
}

EXCHANGES = [
    (
        "Can we split delivery between our sites?|Können Sie an beide Standorte liefern?|Có thể giao hàng đến hai cơ sở không?",
        "Yes. Please send the addresses.|Ja. Bitte schicken Sie die Adressen.|Được. Xin gửi địa chỉ.",
    ),
    (
        "Our team needs a list of prerequisites.|Unser Team braucht die Voraussetzungen.|Nhóm cần danh sách yêu cầu.",
        "We need site access for two engineers.|Zwei Techniker benötigen Zutritt.|Hai kỹ sư cần quyền vào cơ sở.",
    ),
    (
        "Please separate the support costs.|Bitte den Support getrennt ausweisen.|Xin tách chi phí hỗ trợ.",
        "Support appears on the last line.|Support steht in der letzten Zeile.|Chi phí hỗ trợ ở dòng cuối.",
    ),
    (
        "Could we start with one team?|Können wir mit einem Team starten?|Ta có thể bắt đầu với một nhóm không?",
        "Yes, the second team can join later.|Ja, das zweite Team kann später folgen.|Được, nhóm thứ hai có thể tham gia sau.",
    ),
]


def history(data, *, replay=False):
    # Expansion accounts also have a past win. Link current work to the open deal.
    by_company = {d["account"]: n for n, d in reversed(list(enumerate(data["deals"])))}
    for event in _events(data, replay):
        account = event["account"]
        if event.get("lead") is not None:
            links = {"lead": event["lead"]}
        else:
            links = {"contact": account}
            if account in by_company:
                links["deal"] = by_company[account]
        yield dict(event, links=links)


def _events(data, replay):
    day = date.fromisoformat(data["day"])

    def at(days):
        return (day + timedelta(days=days)).isoformat()

    def tr(s):
        return s.split("|")[LOCALES.index(data["locale"])]

    def activity(kind, n, account, days, body, outbound=False, subject=None):
        return dict(
            kind=kind,
            index=n,
            account=account,
            subject=subject or tr(SUBJECTS[kind]),
            body=body,
            day=at(days),
            outbound=outbound,
        )

    for i, body in enumerate(data["inbox"]):
        # Delivery reports, absence notices and invitations are capture inputs.
        # Filing them as buyer correspondence would manufacture engagement.
        if i in (3, 4, 5) and not replay:
            yield activity("email", i, 300 + i, -120 - i, tr(EXCHANGES[i - 3][0]))
            continue
        yield activity("email", i, [40, 58, 59, 60, 61, 62, 4, 40][i], 0 if i == 0 else -1, body, i == 7)
    if replay:
        return
    for i, story in enumerate(data["stories"]):
        quiet = i % 5 == 1
        row = activity("email", 8 + i, i, -83 if quiet else -2, story["message"], quiet, story["title"])
        if i % 5 == 0:
            row["lead"] = i // 5
        yield row
        if quiet:
            yield activity("meeting", i // 5, i, -98, story["document"], subject=tr(SUBJECTS["meeting"]))
    promises = {
        2: (
            "Send Noa the annual subscription quote|Noa das Jahresangebot schicken|Gửi báo giá thuê bao năm cho Noa",
            "Noa needs the price for 25 seats before tomorrow’s call. Include the annual total of €9,500.|Schick Noa vor dem morgigen Gespräch das Jahresangebot über 9.500 € für 25 Plätze.|Noa cần giá cho 25 người dùng trước cuộc gọi ngày mai. Ghi rõ tổng phí năm là 9.500 €.",
        ),
        3: (
            "Confirm the interview dates with Luca|Interviewtermine mit Luca bestätigen|Xác nhận lịch phỏng vấn với Luca",
            "Ask Luca which two engineers can join the first interviews.|Luca fragen, welche zwei Ingenieure bei den ersten Gesprächen dabei sein können.|Hỏi Luca hai kỹ sư nào có thể tham gia vòng phỏng vấn đầu tiên.",
        ),
        4: (
            "Send Lena the pilot scope|Lena den Pilotumfang schicken|Gửi phạm vi thử nghiệm cho Lena",
            "List the credit checks included in the pilot and mark the exclusions.|Enthaltene Bonitätsprüfungen und Ausnahmen im Pilotprojekt aufführen.|Liệt kê các bước kiểm tra tín dụng trong thử nghiệm và các ngoại lệ.",
        ),
    }
    for i in range(8):
        if i in promises:
            subject, body = promises[i]
            task = activity("task", i, 40 + i, i - 2, tr(body), subject=tr(subject))
            yield dict(task, assignee="admin")
            continue
        yield activity(
            "task",
            i,
            40 + i,
            i % 4,
            tr("Confirm the drawing dimensions.|Zeichnungsmaße bestätigen.|Xác nhận kích thước bản vẽ."),
        )
    meetings = (
        "Annual quote for 25 seats with Noa|Jahresangebot für 25 Plätze mit Noa prüfen|Cùng Noa xem báo giá năm cho 25 người",
        "Interview dates with Luca|Interviewtermine mit Luca festlegen|Chốt lịch phỏng vấn với Luca",
        "First week of credit checks with Lena|Bonitätsprüfungen der ersten Woche mit Lena planen|Lên kế hoạch kiểm tra tín dụng tuần đầu với Lena",
        "Order quantities and delivery with Milo|Bestellmenge und Lieferung mit Milo klären|Chốt số lượng và lịch giao với Milo",
    )
    inquiries = (
        (26, "Pilot budget|Pilotbudget|Ngân sách thử nghiệm",
         "Finance needs the itemised estimate to approve our pilot.|Für die Freigabe unseres Piloten braucht die Finanzabteilung eine Kostenübersicht.|Bộ phận tài chính cần bảng chi phí để duyệt thử nghiệm."),
        (8, "Access for the team|Zugänge fürs Team|Quyền truy cập cho nhóm",
         "Can some of our users have read-only access?|Können wir für einen Teil des Teams reine Lesezugänge bekommen?|Một số thành viên có thể chỉ có quyền đọc không?"),
        (10, "Trial records|Testdaten|Dữ liệu thử nghiệm",
         "Please check with us before sending any customer records.|Bitte stimmt den Versand von Kundendaten vorher mit uns ab.|Vui lòng trao đổi với chúng tôi trước khi gửi dữ liệu khách hàng."),
    )
    for kind, count in COUNTS.items():
        start = {"email": 48, "meeting": 8, "task": 8}.get(kind, 0)
        if kind == "task":
            count -= len(WORK)
            for index, (owner, target, offset, title, detail) in enumerate(WORK, count):
                lead = int(target[4:]) if target.startswith("lead") else None
                account = data["leads"][lead]["account"] if lead is not None else int(target[7:])
                row = activity(kind, index, account, offset, tr(detail), subject=tr(title))
                yield dict(row, assignee=owner, lead=lead)
        for n in range(start, count):
            if kind == "email" and n - start < len(inquiries):
                lead, title, text = inquiries[n - start]
                account = data["leads"][lead]["account"]
                yield dict(activity(kind, n, account, -4, tr(text), subject=tr(title)), lead=lead)
                continue
            pair = n // 2
            account = 90 + pair % 260
            age = 4 + (pair * 17 + pair // 260 * 11) % 712
            if kind == "meeting" and n < 12:
                account, age = 42 + n - 8, -(n - 7)
            body = tr(EXCHANGES[(pair + pair // 260) % len(EXCHANGES)][n % 2])
            if kind == "task":
                body = tr("Check the delivery address.|Lieferadresse prüfen.|Kiểm tra địa chỉ giao hàng.")
            if kind == "meeting" and n < 12:
                subject = tr(meetings[n - 8])
                yield dict(activity(kind, n, account, -age, subject, subject=subject), completed=False)
                continue
            if kind == "meeting" and 12 <= n < 92:
                body = tr(
                    "Buyer: Can we start the trial?\nSeller: I will send the plan on {day}.|Kunde: Können wir den Test starten?\nVertrieb: Ich sende den Plan am {day}.|Khách: Ta thử nghiệm được chưa?\nBán hàng: Tôi sẽ gửi kế hoạch vào {day}."
                ).format(day=at(-age + 2))
            yield dict(activity(kind, n, account, -age, body, n % 2 == 1), completed=kind == "task")
