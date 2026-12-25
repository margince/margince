"""Localized answers for the offline reviewer. The application supplies the live fact labels."""

import json
import os
import sys
from datetime import date, timedelta
from pathlib import Path

from edition import LOCALES, next_workday
from history import history
from mail import EXPECTED, addresses


def answers(data):
    index = LOCALES.index(data["locale"])

    def tr(text):
        return text.split("|")[index]

    def future(days):
        return (date.fromisoformat(data["day"]) + timedelta(days=days)).isoformat()

    drawing = next_workday(date.fromisoformat(data["day"]))
    tasks = {e["index"]: e for e in history(data) if e["kind"] == "task"}
    rows = []

    def add(kind, match, why, action="routine", sender=""):
        rows.append(dict(kind=kind, match=match, why=why, action=action, sender=sender))

    def task(n, action="routine", reason=None):
        t = tasks[n]
        add("task", t["subject"], t["subject"] + "\n" + (tr(reason) if reason else t["body"]), action)

    task(2, "act", "Tomorrow’s call is about 25 seats. Send the €9,500 annual price today so Noa can check it before you meet.|Morgen geht es um 25 Plätze. Schick Noa heute den Jahrespreis von 9.500 €, damit sie ihn vor dem Gespräch prüfen kann.|Cuộc gọi ngày mai bàn về 25 tài khoản. Gửi giá 9.500 € mỗi năm để Noa xem trước.")
    task(710, "act", "Ada asked for confirmation today. Both lines cost €36,000 and installation adds €4,000. The drawing is a separate promise.|Ada braucht heute eine Antwort. Beide Linien kosten 36.000 €, die Montage 4.000 €. Die Zeichnung steht separat aus.|Ada cần xác nhận hôm nay. Hai dây chuyền giá 36.000 €, lắp đặt 4.000 €. Bản vẽ vẫn cần gửi riêng.")
    task(713, "act", "Ada needs a quote by {day}. Show the inspection line and optional support separately.|Ada braucht bis {day} ein Angebot. Prüflinie und optionalen Support getrennt ausweisen.|Ada cần báo giá trước {day}. Tách chi phí dây chuyền kiểm tra và hỗ trợ tùy chọn.".replace("{day}", future(2)))
    for n in (701, 700, 706, 702, 715, 714, 712):
        task(n, "act")
    for n in (703, 704, 705, 707, 3, 4, 708, 709, 0):
        task(n)
    task(711, "routine", "Check both sizes now. The drawing is promised for {day}.|Beide Maße jetzt prüfen. Die Zeichnung ist für {day} zugesagt.|Kiểm tra cả hai kích thước. Đã hẹn gửi bản vẽ vào {day}.".replace("{day}", drawing))
    briefs = {
        34: "Noa needs pricing for 25 seats before tomorrow’s call. Send the annual total of €9,500 today.|Noa braucht vor dem morgigen Gespräch den Preis für 25 Plätze. Heute den Jahrespreis von 9.500 € schicken.|Noa cần giá cho 25 tài khoản trước cuộc gọi ngày mai. Gửi tổng phí năm 9.500 € hôm nay.",
        35: "Shortlist two engineers for Luca today. Include start dates so you can agree interview times tomorrow.|Heute zwei technische Profile mit Startterminen für Luca auswählen. Morgen die Interviews vereinbaren.|Chọn hai kỹ sư cho Luca hôm nay. Ghi ngày bắt đầu để chốt lịch phỏng vấn ngày mai.",
        36: "Before sending the pilot scope, ask Lena whether 100 credit checks will cover the first week.|Vor dem Angebot mit Lena klären, ob 100 Bonitätsprüfungen für die erste Woche reichen.|Trước khi gửi phạm vi thử nghiệm, hỏi Lena 100 lượt kiểm tra tín dụng có đủ cho tuần đầu không.",
        37: "Milo’s comparison was due yesterday. Show freight for one shipment and for two deliveries before the order review.|Der Vergleich für Milo war gestern fällig. Vor dem Bestelltermin die Fracht für eine und zwei Lieferungen gegenüberstellen.|Đã trễ một ngày. Gửi Milo so sánh phí vận chuyển một lần và hai đợt trước khi rà soát đơn hàng.",
        32: "Both installations are included in the €40,000 quote. Confirm this today and send the drawing by {day}.|Beide Montagen sind im Angebot über 40.000 € enthalten. Heute bestätigen und die Zeichnung bis {day} senden.|Báo giá 40.000 € đã gồm lắp đặt cả hai dây chuyền. Xác nhận hôm nay và gửi bản vẽ trước {day}.".replace("{day}",drawing),
        33: "The rollout call is overdue. Ask Elin which site goes first and who approves deployment.|Der Anruf zum Rollout ist überfällig. Elin nach dem ersten Standort und der Freigabe fragen.|Đã trễ hẹn gọi Elin. Hỏi địa điểm triển khai đầu tiên và người phê duyệt.",
        0: "The proposal went out 83 days ago. Check who approves the trial before reopening the scope discussion.|Das Angebot ging vor 83 Tagen raus. Vor dem nächsten Gespräch klären, wer den Test freigibt.|Đã gửi đề xuất 83 ngày trước. Xác định người duyệt thử nghiệm trước khi trao đổi lại về phạm vi.",
        3: "The buyer asked to wait until {day}. Leave the proposal alone until then.|Der Kunde bittet um eine Pause bis {day}. Vorher nicht nachfassen.|Khách hàng yêu cầu đợi đến {day}. Chưa liên hệ lại trước ngày đó.".replace("{day}",future(4)),
    }
    briefs.update({
        6: "The buyer asked about a second site. Confirm whether migration support covers both locations.|Der Kunde fragt nach einem zweiten Standort. Klären, ob die Migration beide Standorte abdeckt.|Khách hàng hỏi về cơ sở thứ hai. Kiểm tra phạm vi hỗ trợ chuyển đổi cho cả hai nơi.",
        12: "The search proposal went out 83 days ago. The scope still needs confirmation.|Das Angebot für die Personalsuche ging vor 83 Tagen raus. Der Umfang ist noch zu klären.|Đã gửi đề xuất tuyển dụng 83 ngày trước. Phạm vi vẫn cần xác nhận.",
        19: "The customer asked for no contact before {day}.|Der Kunde möchte vor {day} keinen Kontakt.|Khách hàng yêu cầu đợi đến {day} mới liên hệ.".replace("{day}", future(4)),
        25: "Purchasing approved the pilot. That covers the study trial, not a full rollout.|Der Einkauf hat den Pilot für die Studie freigegeben. Die Einführung ist noch offen.|Bộ phận mua hàng đã duyệt thử nghiệm nghiên cứu. Chưa có xác nhận triển khai toàn bộ.",
    })
    for n in (40,48,56,64,72):
        briefs[n] = "No customer message confirms a trial date for the inspection line.|Für den Test der Prüflinie liegt keine Terminbestätigung vom Kunden vor.|Chưa có tin nhắn xác nhận ngày chạy thử dây chuyền kiểm tra."
    for n, text in briefs.items():
        add("deal", data["deals"][n]["name"], tr(text))
    for n in range(5):
        lead = data["leads"][n]
        product = data["deals"][4*n]["name"].split(" · ")[-1]
        add("lead", lead["full_name"], tr("Quote {product} for {name}\nInclude support as a separate option by {day}.|Angebot für {name} vorbereiten\n{product} und optionalen Support bis {day} getrennt ausweisen.|Gửi báo giá cho {name}\nTách chi phí {product} và hỗ trợ trước {day}.").format(name=lead["full_name"],product=product,day=future(2)), "routine" if n<3 else "act")
    for n in (700,702,703,704,707,708):
        t=tasks[n]
        add("lead",data["leads"][t["lead"]]["full_name"],t["body"])
    add("task", tr("Follow up with the new lead|Beim neuen Lead nachfassen|Liên hệ lại với lead mới"),
        tr("Use the original inquiry for the quote and support option. Avoid a second introduction.|Angebot und Support direkt in der Anfrage beantworten. Keine zweite Vorstellung schicken.|Trả lời báo giá và hỗ trợ trong yêu cầu gốc. Không gửi thêm thư giới thiệu."))
    # The same correspondence can also arrive as a separate inbox fact.
    for event in history(data):
        n = event["index"]
        if event["kind"] != "email" or event["outbound"] or n in (3, 4, 5):
            continue
        if n >= len(data["inbox"]) + len(data["stories"]):
            break
        sender, _ = addresses(data, event)
        if n < len(data["inbox"]):
            reason = tr(EXPECTED[n])
        else:
            story = data["stories"][n - len(data["inbox"])]
            reason = story["action"]
            if story["id"].endswith(".wait"):
                reason = tr(briefs[3])
        add("email", event["subject"], reason, sender=sender)
    return rows


def prepare(folder, port):
    from load import Seed

    data = json.loads((folder / "edition.json").read_text())
    seed = Seed(port, input(), data["locale"], folder, date.fromisoformat(data["day"]))
    for email in ["admin@demo.test", data["seats"][0]["email"], data["seats"][10]["email"]]:
        # The app requests the read-only default on first visit. Finish loading first.
        seed.headers = {"Content-Type": "application/json"}
        seed.request("auth/login", dict(email=email, password=os.environ["ADMIN_PASSWORD"]))
        try:
            grant = seed.request("me/agent-grants/home_review", dict(granted=True, if_unanswered=True), "PUT")
            if grant["state"] != "granted":
                raise SystemExit("Home review is disabled for a presenter")
        finally:
            seed.request("auth/logout", {})
    seed.conn.close()
    return answers(data)


if __name__ == "__main__":
    print(json.dumps(prepare(Path(sys.argv[1]), sys.argv[2])))
