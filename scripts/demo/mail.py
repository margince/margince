"""Export the eight synthetic messages for offline import rehearsals."""

from datetime import date, datetime, time, timedelta, timezone
from email.message import EmailMessage
from email.policy import SMTP
from email.utils import format_datetime
from html import escape

from zoneinfo import ZoneInfo

from edition import zone
from history import history

EXPECTED = [
    "One reply today. The offer includes fitting both lines.|Eine Antwort heute. Die Montage beider Linien ist enthalten.|Một phản hồi hôm nay. Giá đã gồm lắp cả hai dây chuyền.",
    "Delivery notice. No answer due.|Versandmeldung. Keine Antwort nötig.|Thông báo giao hàng. Không cần trả lời.",
    "Newsletter. No buyer request.|Rundbrief. Keine Kundenanfrage.|Bản tin. Khách không yêu cầu gì.",
    "Out of office. No reply credit.|Abwesenheit. Keine Antwortpunkte.|Vắng mặt. Không tính là đã phản hồi.",
    "Failed delivery. No buyer engagement.|Zustellfehler. Keine Kundenreaktion.|Gửi lỗi. Không tính là khách đã tương tác.",
    "Update the calendar once. No sales task.|Kalender einmal ändern. Keine Vertriebsaufgabe.|Cập nhật lịch một lần. Không tạo việc bán hàng.",
    "Respect the buyer’s pause.|Wartefrist beachten.|Tôn trọng đề nghị chờ của khách.",
    "The drawing remains due after the installation reply.|Die Zeichnung bleibt nach der Montageantwort fällig.|Trả lời về lắp đặt xong vẫn còn phải gửi bản vẽ.",
]


def timestamp(data, event):
    day = date.fromisoformat(event["day"])
    if event["kind"] == "email" and event["index"] == 0:
        return datetime.combine(day, time(tzinfo=ZoneInfo(zone(data["locale"]))))
    if event["kind"] == "meeting" and 8 <= event["index"] < 12:
        slot = [(9, 30), (14, 0), (10, 30), (11, 0)][event["index"] - 8]
        return datetime.combine(day, time(*slot, tzinfo=ZoneInfo(zone(data["locale"]))))
    instant = datetime.combine(day, time(10 if event["outbound"] else 8, tzinfo=timezone.utc))
    if event["kind"] == "email" and "lead" in event["links"]:
        # A batch of imported inquiries should preserve distinct arrival times.
        instant += timedelta(minutes=event["index"] * 43 % 114)
    return instant


def seller_seat(data, event):
    # The first eight messages form one inbox, including a colleague’s paused deal.
    if event["kind"] == "email" and event["index"] < 8:
        return 10
    if event.get("assignee") is not None:
        return event["assignee"]
    links = event["links"]
    if "lead" in links:
        return data["leads"][links["lead"]]["owner"]
    if "deal" in links:
        return data["deals"][links["deal"]]["owner"]
    return event["account"] % 8


def addresses(data, event):
    links = event["links"]
    if "lead" in links:
        buyer = data["leads"][links["lead"]]["email"]
    else:
        buyer = data["contacts"][links["contact"]]["email"]
    owner = seller_seat(data, event)
    seller = "admin@demo.test" if owner == "admin" else data["seats"][owner]["email"]
    return (seller, buyer) if event["outbound"] else (buyer, seller)


def inbox(data, folder, tr):
    title = tr("Inbox exercise|Posteingang prüfen|Kiểm tra hộp thư")
    html = [f'<section id="inbox"><h2>{title}</h2>']
    for event in history(data, replay=True):
        n = event["index"]
        msg = EmailMessage(policy=SMTP)
        msg["From"], msg["To"] = addresses(data, event)
        if n == 4:
            msg.replace_header("From", "postmaster@" + data["accounts"][event["account"]]["domain"])
        local = f"exercise-{n}" if 1 <= n <= 5 else f"m{n}"
        msg["Message-ID"] = f"<{local}@lattice.example>"
        msg["Date"] = format_datetime(timestamp(data, event))
        msg["Subject"] = event["body"].split(".")[0] if n in (3, 4, 5) else event["subject"]
        if n in (3, 4):
            msg["Auto-Submitted"] = "auto-replied" if n == 3 else "auto-generated"
        if n == 2:
            msg["List-ID"] = "<news.lattice.example>"
        msg.set_content(event["body"])
        if n == 5:
            day = (date.fromisoformat(data["day"]) + timedelta(days=2)).strftime("%Y%m%d")
            calendar = "\r\n".join(
                [
                    "BEGIN:VCALENDAR",
                    "VERSION:2.0",
                    "PRODID:-//Lattice Vale//Demo//EN",
                    "METHOD:REQUEST",
                    "BEGIN:VEVENT",
                    "UID:trial@lattice.example",
                    "SEQUENCE:2",
                    f"DTSTAMP:{event['day'].replace('-', '')}T080000Z",
                    f"DTSTART:{day}T090000Z",
                    f"DTEND:{day}T093000Z",
                    f"ORGANIZER:mailto:{msg['From']}",
                    f"ATTENDEE:mailto:{msg['To']}",
                    "SUMMARY:" + event["subject"],
                    "END:VEVENT",
                    "END:VCALENDAR",
                    "",
                ]
            )
            msg.add_alternative(calendar, subtype="calendar", params={"method": "REQUEST"})
        filename = f"message-{n + 1}.eml"
        (folder / filename).write_bytes(msg.as_bytes())
        html.append(
            f'<details><summary>{n + 1}. {escape(event["body"])}</summary><p>{tr(EXPECTED[n])}</p><a href="{filename}" download>{filename}</a></details>'
        )
    return html + ["</section>"]
