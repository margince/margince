"""Activity evidence for the daily edition and its background accounts."""

from datetime import date, timedelta

from conversations import BRIEFINGS, QUESTIONS, lead_mail
from edition import LOCALES, next_workday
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
        "Two locations|Zwei Standorte|Hai cơ sở",
        "Can we split delivery between our sites?|Können Sie an beide Standorte liefern?|Có thể giao hàng đến hai cơ sở không?",
        "Yes. Please send the addresses.|Ja. Bitte schicken Sie die Adressen.|Được. Xin gửi địa chỉ.",
    ),
    (
        "Site access|Zutritt|Quyền vào cơ sở",
        "Our team needs a list of prerequisites.|Unser Team braucht die Voraussetzungen.|Nhóm cần danh sách yêu cầu.",
        "We need site access for two engineers.|Zwei Techniker benötigen Zutritt.|Hai kỹ sư cần quyền vào cơ sở.",
    ),
    (
        "Support costs|Supportkosten|Phí hỗ trợ",
        "Please separate the support costs.|Bitte den Support getrennt ausweisen.|Xin tách chi phí hỗ trợ.",
        "Support appears on the last line.|Support steht in der letzten Zeile.|Chi phí hỗ trợ ở dòng cuối.",
    ),
    (
        "First team|Erstes Team|Nhóm đầu tiên",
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
            links = {"contact": event.get("contact", account)}
            if account in by_company:
                links["deal"] = event.get("deal", by_company[account])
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
            subject=subject or data["accounts"][account]["product"] + " · " + tr(SUBJECTS[kind]),
            body=body,
            day=at(days),
            outbound=outbound,
        )

    for i, body in enumerate(data["inbox"]):
        if i in (1, 2) and not replay:
            # Keep the dispatch and bulletin out of the subscription and hiring deals.
            account = {1: 58, 2: 59}[i]
            text = tr(
                "Thanks, the annual subscription terms are clear.|Danke, die Konditionen für das Jahresabo sind klar.|Cảm ơn, tôi đã hiểu các điều khoản của gói thuê bao năm."
                if i == 1
                else "Both engineers have confirmed the interviews. Thank you.|Beide Ingenieure haben die Gespräche bestätigt. Vielen Dank.|Cả hai kỹ sư đã xác nhận lịch phỏng vấn. Cảm ơn bạn."
            )
            yield activity(
                "email", i, account, -1, text + "\n\n" + data["contacts"][account]["full_name"],
                subject=data["accounts"][account]["product"],
            )
            continue
        # Delivery reports, absence notices and invitations are capture inputs.
        # Filing them as buyer correspondence would manufacture engagement.
        if i in (3, 4, 5) and not replay:
            yield activity("email", i, 300 + i, -120 - i, tr(EXCHANGES[i - 3][1]))
            continue
        topics = [
            "Installation and drawings|Montage und Zeichnungen|Lắp đặt và bản vẽ",
            "Dispatch|Versand|Giao hàng",
            "Bulletin|Rundbrief|Bản tin",
            "||",
            "||",
            "||",
            "Decision date|Entscheidungstermin|Ngày quyết định",
        ]
        row = activity(
            "email",
            i,
            [40, 325, 328, 60, 61, 62, 4, 40][i],
            0 if i == 0 else -1,
            body,
            i == 7,
            tr(topics[0 if i == 7 else i]),
        )
        yield dict(row, thread=7 if i == 0 else i)
    if replay:
        return
    for i, story in enumerate(data["stories"]):
        quiet = i % 5 == 1
        row = activity("email", 8 + i, i, -83 if quiet else -2, story["message"], quiet, story["title"])
        if i % 5 == 0:
            row["lead"] = i // 5
        if not quiet:
            sender = data["leads"][i // 5] if i % 5 == 0 else data["contacts"][i]
            row["body"] += "\n\n" + sender["full_name"]
        yield row
        if quiet:
            yield activity(
                "meeting",
                i // 5,
                i,
                -98,
                story["document"] + " · " + data["contacts"][i]["full_name"],
                subject=tr(SUBJECTS["meeting"]) + " · " + data["accounts"][i]["product"],
            )
    promises = {
        2: (
            "Send Noa the annual subscription quote|Noa das Jahresangebot schicken|Gửi báo giá thuê bao năm cho Noa",
            "Noa needs the price for 25 seats before the call on {date}. Include the annual total of €9,500.|Noa braucht vor dem Gespräch am {date} den Preis für 25 Plätze. Den Jahrespreis von 9.500 € angeben.|Noa cần giá cho 25 người dùng trước cuộc gọi ngày {date}. Ghi rõ tổng phí năm là 9.500 €.",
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
            task = activity("task", i, 40 + i, i - 2, tr(body).format(date=at(i-1)), subject=tr(subject))
            yield dict(task, assignee="admin", task_type="reply")
            continue
        if i == 1:
            yield dict(
                activity(
                    "task",
                    i,
                    41,
                    1,
                    tr(
                        "Confirm the deployment lead internally.|Intern die technische Leitung für den Start klären.|Xác nhận người phụ trách kỹ thuật nội bộ."
                    ),
                    subject=tr("Migration staffing|Besetzung für die Migration|Nhân sự chuyển đổi"),
                ),
                assignee=1,
                task_type="do",
            )
            continue
        yield dict(
            activity(
                "task",
                i,
                40 + i,
                -15 - i,
                tr(
                    "Scope confirmed with {name}.|Umfang mit {name} abgestimmt.|Đã thống nhất phạm vi với {name}."
                ).format(name=data["contacts"][40 + i]["full_name"]),
                subject=data["accounts"][40 + i]["product"],
            ),
            completed=True,
        )
    kind = "task"
    count = COUNTS[kind] - len(WORK)
    for index, (owner, target, offset, task_type, title, detail) in enumerate(WORK, count):
        lead = int(target[4:]) if target.startswith("lead") else None
        account = data["leads"][lead]["account"] if lead is not None else int(target[7:])
        row = activity(kind, index, account, offset or 0, tr(detail), subject=tr(title))
        if offset is None:
            row["day"] = next_workday(day)
        yield dict(row, assignee=owner, lead=lead, task_type=task_type)

    greetings = {}
    for lead in data["leads"]:
        key = lead["account"], lead["full_name"].split()[0]
        greetings[key] = greetings.get(key, 0) + 1
    n = 48
    for lead, age, lines in lead_mail(data, tr, at):
        buyer = data["leads"][lead]
        account = buyer["account"]
        company = data["accounts"][account]
        subject = company["display_name"] + " · " + company["product"]
        first = n
        for offset, (outbound, text) in enumerate(lines):
            name = buyer["full_name"]
            body = (
                tr("Hello |Hallo |Chào ")
                + (name if greetings[account, name.split()[0]] > 1 else name.split()[0])
                + ",\n\n"
                + text
                + "\n\n"
                + company["address"]["city"]
                + " · "
                + company["product"]
                if outbound
                else text + "\n\n" + name
            )
            yield dict(
                activity("email", n, account, offset - age, body, outbound, subject), lead=lead, thread=first
            )
            n += 1

    for account, (title, request) in enumerate(BRIEFINGS, 41):
        name = data["contacts"][account]["full_name"]
        day_offset = account - 41
        body = tr(request).format(date=at(day_offset))
        yield activity("email", n, account, -3, body + "\n\n" + name, subject=tr(title))
        n += 1
        if day_offset:
            task = next(e for e in WORK if e[1] == f"account{account}") if account != 42 else None
            agenda = tr(task[-1] if task else promises[2][1])
            yield activity(
                "meeting", 7 + day_offset, account, day_offset, agenda, subject=tr(title) + " · " + name
            )

    def closed_age(deal):
        return (day - date.fromisoformat(deal["close"])).days if deal["stage"] in ("Won", "Lost") else 0

    # A past order belongs to the old deal, even when its expansion is open.
    for index, deal in enumerate(data["deals"]):
        age = closed_age(deal)
        if not age:
            continue
        account = deal["account"]
        text = (
            tr(
                "We confirm the order for {amount} EUR.|Wir bestätigen den Auftrag über {amount} EUR.|Chúng tôi xác nhận đơn hàng trị giá {amount} EUR."
            )
            if deal["stage"] == "Won"
            else tr(
                "The price of {amount} EUR exceeds our budget. We have cancelled the purchase.|{amount} EUR liegen über unserem Budget. Wir haben die Bestellung abgesagt.|Mức {amount} EUR vượt ngân sách. Chúng tôi đã hủy kế hoạch mua."
            )
        )
        body = (
            text.format(amount=deal["amount_minor"] // 100) + "\n\n" + data["contacts"][account]["full_name"]
        )
        yield dict(activity("email", n, account, -age - 1, body, subject=deal["name"]), deal=index)
        n += 1

    cutoff = {}
    for deal in data["deals"]:
        account = deal["account"]
        cutoff[account] = max(cutoff.get(account, 0), closed_age(deal))

    def before_decision(account, c):
        return cutoff.get(account, 0) + (112 if account in range(1, 40, 5) else 18) + c % 43

    contacts = data["contacts"]
    for j in range(COUNTS["email"] - n):
        pair = j // 2
        c = pair % len(contacts)
        buyer = contacts[c]
        account = buyer["account"]
        company = data["accounts"][account]
        age = before_decision(account, c) + pair // len(contacts) * 50
        rounds = [(None, *QUESTIONS[company["sector"]]), *EXCHANGES]
        title, question, answer = rounds[
            (pair // len(contacts) + (0 if c < 350 else 1 if c < 700 else 2)) % len(rounds)
        ]
        outbound = j % 2 == 1
        name = buyer["full_name"]
        qty = 4 + pair * 7 % 53
        topic = tr(title) if title else company["product"]
        subject = topic + " · " + company["display_name"] + " · " + at(-age)
        text = tr(answer if outbound else question).format(qty=qty)
        body = (
            tr("Hello |Hallo |Chào ")
            + name.split()[0]
            + ",\n\n"
            + text
            + "\n\n"
            + company["display_name"]
            + " · "
            + at(-age)
            if outbound
            else text + "\n\n" + name + "\n" + company["display_name"]
        )
        yield dict(
            activity("email", n + j, account, -age + j % 2, body, outbound, subject),
            contact=c,
            thread=n + pair * 2,
        )

    for kind, start in [("meeting", 12), ("message", 0), ("call", 0), ("note", 0), ("task", 8)]:
        stop = COUNTS[kind] - (len(WORK) if kind == "task" else 0)
        for j in range(start, stop):
            if kind == "message" and j < 6:
                if j == 5:
                    yield dict(
                        activity(
                            kind,
                            j,
                            data["leads"][26]["account"],
                            -5,
                            tr(
                                "The budget meeting is confirmed.|Der Termin für die Budgetrunde steht.|Đã chốt lịch họp ngân sách."
                            ),
                            subject=tr("Pilot budget|Pilotbudget|Ngân sách thử nghiệm"),
                        ),
                        lead=26,
                    )
                    continue
                title, _ = BRIEFINGS[j]
                updates = [
                    "The first site still needs a technical lead.|Für den ersten Standort fehlt noch die technische Leitung.|Cơ sở đầu tiên vẫn thiếu trưởng nhóm kỹ thuật.",
                    "All 25 seats need editing access.|Alle 25 Nutzer brauchen Schreibrechte.|Cả 25 người đều cần quyền chỉnh sửa.",
                    "Both engineers need German at B2 level.|Beide müssen Deutsch auf B2-Niveau sprechen.|Cả hai kỹ sư cần tiếng Đức trình độ B2.",
                    "We can only use anonymised files.|Wir dürfen nur anonymisierte Daten verwenden.|Chỉ được dùng tệp ẩn danh.",
                    "Our receiving dock closes at 15:00.|Unsere Warenannahme schließt um 15 Uhr.|Kho nhận hàng đóng lúc 15 giờ.",
                ]
                yield activity(kind, j, 41 + j, -2, tr(updates[j]), subject=tr(title))
                continue
            # The chat books the meeting, the call confirms it and the note records its result.
            sequence = j // 2 - 3 if kind == "message" else j - start
            c = (sequence * 37 + 12) % len(contacts)
            buyer = contacts[c]
            account = buyer["account"]
            company = data["accounts"][account]
            question, answer = [tr(line).format(qty=4 + c * 7 % 53) for line in QUESTIONS[company["sector"]]]
            age = before_decision(account, c)
            name = buyer["full_name"]
            city = company["address"]["city"]
            subject = company["product"] + " · " + name
            outbound = kind == "message" and j % 2 == 1
            if kind == "message":
                age += 3
                replies = [
                    (
                        "Is {day} good for a meeting in {city} about {topic}?|Passt der {day} für ein Gespräch in {city} zum Thema „{topic}“?|Mình bàn về {topic} tại {city} ngày {day} được không?",
                        "Yes, {name}. I'll bring the cost breakdown for {topic}.|Gerne, {name}. Ich bringe die Kostenaufstellung für {topic} mit.|Được, {name}. Tôi sẽ mang bảng chi phí cho {topic}.",
                    ),
                    (
                        "Can our buying team join the {topic} discussion on {day}?|Kann unser Einkauf am {day} beim Thema „{topic}“ dabei sein?|Bộ phận thu mua tham gia buổi họp về {topic} ngày {day} được không?",
                        "Of course, {name}. I'll reserve the larger room in {city}.|Klar, {name}. Ich reserviere den großen Raum in {city}.|Được, {name}. Tôi sẽ đặt phòng lớn ở {city}.",
                    ),
                    (
                        "Please include the trial costs when we meet on {day} in {city}.|Bitte am {day} in {city} auch die Testkosten mitbringen.|Vui lòng mang theo chi phí thử nghiệm khi gặp ở {city} ngày {day}.",
                        "Will do, {name}. The figures for {topic} are ready.|Mache ich, {name}. Die Zahlen für {topic} sind fertig.|Được, {name}. Đã có số liệu cho {topic}.",
                    ),
                    (
                        "Could you come to our {city} office on {day}? We need to settle the scope for {topic}.|Können Sie am {day} zu uns nach {city} kommen? Es geht um den Umfang für {topic}.|Ngày {day} anh chị đến văn phòng {city} để chốt phạm vi {topic} được không?",
                        "Yes, {name}. I'll be at reception in {city} ten minutes early.|Ja, {name}. Ich bin zehn Minuten vorher am Empfang in {city}.|Được, {name}. Tôi sẽ đến quầy lễ tân ở {city} sớm mười phút.",
                    ),
                ]
                body = tr(replies[sequence % len(replies)][int(outbound)]).format(
                    name=name.split()[0], city=city, topic=company["product"], day=at(-age + 2)
                )
            elif kind == "meeting":
                age += 1
                speaker = tr("Sales|Vertrieb|Kinh doanh")
                body = f"{name}: {question}\n{speaker}: {answer}"
                if 12 <= j < 92:
                    body += (
                        "\n"
                        + name
                        + ": "
                        + tr(
                            "Please document that for our team in {city}.|Bitte halten Sie das für unser Team in {city} fest.|Vui lòng ghi lại cho nhóm tại {city}."
                        ).format(city=city)
                    )
                    body += (
                        "\n"
                        + speaker
                        + ": "
                        + tr(
                            "I'll send the details on {day}.|Ich schicke die Details am {day}.|Tôi sẽ gửi chi tiết vào {day}."
                        ).format(day=at(-age + 2))
                    )
            elif kind == "call":
                age += 2
                body = (
                    tr(
                        "{name} confirmed the agenda for {city}. First question: |{name} hat die Agenda für {city} bestätigt. Erste Frage: |{name} đã xác nhận nội dung trao đổi tại {city}. Câu hỏi đầu tiên: "
                    ).format(name=name, city=city)
                    + question
                )
            elif kind == "note":
                body = (
                    name
                    + " · "
                    + city
                    + "\n"
                    + tr("Agreed scope|Vereinbarter Umfang|Phạm vi đã thống nhất")
                    + " · "
                    + company["product"]
                    + "\n"
                    + answer
                )
            else:
                body = (
                    question
                    + "\n"
                    + tr("Confirmed with |Geklärt mit |Đã xác nhận với ")
                    + name
                    + " · "
                    + at(-age + 1)
                )
                subject = tr("Answer |Rückfrage von |Phản hồi ") + name + " · " + company["product"]
            yield dict(
                activity(kind, j, account, -age, body, outbound, subject), contact=c, completed=kind == "task"
            )
