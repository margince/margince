"""Buyer requests and their replies. An unanswered message stays unanswered."""

from datetime import date

# The same requests drive the dated tasks and the upcoming meetings.
REQUESTS = {
    8: "We need accounts for our team and external auditors. Do readers need paid seats too?|Wir brauchen Zugänge für unser Team und externe Prüfer. Kosten reine Lesezugänge auch etwas?|Nhóm tôi và kiểm toán viên bên ngoài cần tài khoản. Tài khoản chỉ đọc có mất phí không?",
    9: "Can we talk this week? We need a site engineer and a team lead. I can do afternoons.|Können wir diese Woche telefonieren? Wir suchen eine Bauleitung und eine Teamleitung. Nachmittags passt es mir.|Tuần này mình gọi vào buổi chiều được không? Bên tôi cần một kỹ sư công trường và một trưởng nhóm.",
    10: "Our security team won't release client files for a trial. Is there another way to test the checks?|Unsere IT gibt keine Kundendaten für den Test frei. Wie können wir die Prüfung trotzdem ausprobieren?|Bộ phận bảo mật không cho dùng hồ sơ khách hàng để thử nghiệm. Có cách nào khác để thử quy trình thẩm định không?",
    26: "Finance will discuss the pilot on {date}. Can you check back with me afterwards?|Am {date} bespricht die Finanzabteilung den Pilotversuch. Melden Sie sich danach noch einmal bei mir?|Phòng tài chính sẽ bàn về dự án thử nghiệm vào {date}. Sau đó anh chị liên hệ lại với tôi nhé.",
    71: "Would a technical workshop help your team compare the two rollout options?|Würde ein technischer Workshop Ihrem Team helfen, die beiden Varianten für den Start zu vergleichen?|Một buổi trao đổi kỹ thuật có giúp nhóm mình so sánh hai phương án triển khai không?",
    131: "We help parts suppliers sort returns by warehouse. Who handles that at Bellure?|Wir helfen Ersatzteilhändlern, Retouren nach Lager zu sortieren. Wer kümmert sich bei Bellure darum?|Bên tôi hỗ trợ nhà cung cấp phụ tùng phân loại hàng trả theo kho. Ở Bellure ai phụ trách việc này?",
}

BRIEFINGS = [
    (
        "First site|Erster Standort|Cơ sở đầu tiên",
        "Can you call me about the first migration? We still need to agree who signs it off.|Rufen Sie mich bitte wegen der ersten Migration an. Wer sie abnimmt, ist noch offen.|Anh chị gọi lại cho tôi về đợt chuyển đổi đầu tiên nhé. Hai bên cần thống nhất người nghiệm thu.",
    ),
    (
        "25 seats|25 Lizenzen|25 tài khoản",
        "Please send the annual quote for 25 seats before our call on {date}. Is €9,500 still correct?|Bitte schicken Sie mir vor unserem Gespräch am {date} das Jahresangebot für 25 Lizenzen. Bleibt es bei 9.500 €?|Vui lòng gửi báo giá năm cho 25 tài khoản trước cuộc gọi ngày {date}. Tổng phí vẫn là 9.500 € chứ?",
    ),
    (
        "First interviews|Erstgespräche|Phỏng vấn vòng đầu",
        "Please send two engineering profiles with their earliest start dates. Can we agree interview slots on {date}?|Bitte schicken Sie mir zwei Ingenieurprofile mit dem frühesten Eintrittstermin. Können wir am {date} die Gesprächstermine festlegen?|Xin gửi hồ sơ hai kỹ sư và ngày có thể bắt đầu. Ngày {date} mình chốt lịch phỏng vấn được không?",
    ),
    (
        "Pilot scope|Umfang des Piloten|Phạm vi thử nghiệm",
        "Will 100 credit checks cover the first week? Please list exclusions before we meet on {date}.|Reichen 100 Bonitätsprüfungen für die erste Woche? Bitte schicken Sie mir vor dem Termin am {date} auch die Ausschlüsse.|100 lượt thẩm định có đủ cho tuần đầu không? Vui lòng liệt kê các trường hợp loại trừ trước buổi họp ngày {date}.",
    ),
    (
        "Split delivery|Teillieferung|Giao hàng hai đợt",
        "Can you price one shipment and two separate deliveries for the 80 kits? Show freight separately before the order review on {date}.|Was kosten eine Gesamtlieferung und zwei Teillieferungen für die 80 Sets? Bitte die Fracht vor unserer Besprechung am {date} separat ausweisen.|Xin báo giá giao 80 bộ một lần và chia hai đợt. Vui lòng tách phí vận chuyển trước buổi duyệt đơn ngày {date}.",
    ),
]

QUESTIONS = [
    (
        "Can we test {qty} parts on the inspection line?|Können wir {qty} Teile auf der Prüflinie testen?|Chúng tôi có thể thử {qty} chi tiết trên dây chuyền không?",
        "Yes. Please label the samples by batch so the results can be compared.|Ja. Bitte die Muster nach Charge kennzeichnen, damit wir die Ergebnisse vergleichen können.|Được. Vui lòng đánh dấu mẫu theo lô để đối chiếu kết quả.",
    ),
    (
        "How long will the migration of {qty} servers take?|Wie lange dauert der Umzug von {qty} Servern?|Chuyển {qty} máy chủ mất bao lâu?",
        "Allow two weekends. We can test the rollback in the first window.|Planen Sie zwei Wochenenden ein. Im ersten Zeitfenster testen wir die Rückkehr zum alten System.|Dự kiến hai cuối tuần. Đợt đầu sẽ thử khôi phục hệ thống cũ.",
    ),
    (
        "Can we add {qty} seats during the year?|Können wir im laufenden Jahr {qty} Lizenzen ergänzen?|Giữa năm có thể thêm {qty} tài khoản không?",
        "Yes. We charge only for the months left on your contract.|Ja, wir berechnen nur die verbleibenden Vertragsmonate.|Được, chúng tôi chỉ tính phí các tháng còn lại trong hợp đồng.",
    ),
    (
        "Can your team screen {qty} applicants before the interviews?|Können Sie vor den Gesprächen {qty} Bewerbungen prüfen?|Nhóm có thể sàng lọc {qty} hồ sơ trước khi phỏng vấn không?",
        "Yes. The shortlist will include availability and language skills.|Ja, in der Vorauswahl stehen auch Verfügbarkeit und Sprachkenntnisse.|Được. Danh sách rút gọn sẽ ghi ngày có thể bắt đầu và trình độ ngoại ngữ.",
    ),
    (
        "Can we run {qty} checks without using customer names?|Können wir {qty} Prüfungen ohne Kundennamen durchführen?|Có thể chạy {qty} lượt thẩm định mà không dùng tên khách không?",
        "Yes. Use the anonymous test file in the pilot environment.|Ja. Nutzen Sie dafür die anonymisierte Testdatei in der Pilotumgebung.|Được. Hãy dùng tệp ẩn danh trong môi trường thử nghiệm.",
    ),
    (
        "Is there a price break at {qty} sets?|Gilt ab {qty} Sets ein Mengenrabatt?|Đặt {qty} bộ có được giảm giá không?",
        "Yes, if you order together. We can still split the shipments.|Ja, bei gemeinsamer Bestellung. Teillieferungen bleiben möglich.|Có, nếu đặt chung một đơn. Vẫn có thể chia đợt giao.",
    ),
    (
        "Can you compare {qty} distributors in the study?|Können Sie in der Studie {qty} Vertriebspartner vergleichen?|Nghiên cứu có thể so sánh {qty} nhà phân phối không?",
        "Yes. We will compare territory, margins and service coverage.|Ja. Wir vergleichen Gebiete, Margen und Serviceabdeckung.|Được. Báo cáo sẽ đối chiếu địa bàn, biên lợi nhuận và phạm vi dịch vụ.",
    ),
    (
        "Can we track temperatures on {qty} routes?|Können wir die Temperatur auf {qty} Routen verfolgen?|Có thể theo dõi nhiệt độ trên {qty} tuyến không?",
        "Yes. Each truck exports its own temperature log.|Ja. Jeder Lkw liefert ein eigenes Temperaturprotokoll.|Được. Mỗi xe xuất một nhật ký nhiệt độ riêng.",
    ),
]


def lead_mail(data, tr, at):
    for n, lead in enumerate(data["leads"]):
        group, i = lead["group"], lead["account"]
        if group == "dormant" or n < 8:
            continue
        account = data["accounts"][i]
        question, answer = [tr(line).format(qty=5 + n % 42) for line in QUESTIONS[account["sector"]]]
        if n in REQUESTS:
            question = tr(REQUESTS[n]).format(date=at(-3))
        age = 1 if group == "new" else 4 + n % 9
        if group == "converted":
            age = max(
                age,
                14
                + (
                    date.fromisoformat(data["day"]) - date.fromisoformat(data["deals"][n - 218]["close"])
                ).days,
            )
        if group == "disqualified":
            age += 35
        if group == "outbound":
            if n not in REQUESTS:
                question = tr(
                    "Who at {brand} evaluates suppliers for this project?|Wer bei {brand} entscheidet über die Anbieter für dieses Projekt?|Ai ở {brand} phụ trách đánh giá nhà cung cấp cho dự án này?"
                ).format(brand=account["display_name"])
            lines = [(True, question)]
        elif group == "waiting":
            lines = [
                (False, question),
                (
                    True,
                    answer
                    + " "
                    + tr(
                        "Would a call help?|Sollen wir dazu telefonieren?|Mình trao đổi qua điện thoại nhé?"
                    ),
                ),
            ]
            if n == 71:
                lines = [(True, question)]
        elif group == "disqualified":
            lines = [
                (True, tr("Is this project still open?|Ist das Projekt noch offen?|Dự án này còn mở không?")),
                (
                    False,
                    tr(
                        "We already signed with another provider.|Wir haben schon bei einem anderen Anbieter unterschrieben.|Chúng tôi đã ký với nhà cung cấp khác."
                    ),
                ),
            ]
        elif group == "new":
            lines = [(False, question)]
        elif n == 26:
            lines = [
                (
                    True,
                    tr(
                        "Has finance reviewed the pilot costs?|Hat die Finanzabteilung die Kosten für den Piloten geprüft?|Phòng tài chính đã xem chi phí thử nghiệm chưa?"
                    ),
                ),
                (False, question),
            ]
        else:
            lines = [
                (False, question),
                (True, answer),
                (
                    False,
                    tr(
                        "That works. Please send a proposal for {city}.|Das passt. Bitte schicken Sie uns ein Angebot für {city}.|Phù hợp rồi. Xin gửi báo giá cho cơ sở tại {city}."
                    ).format(city=account["address"]["city"]),
                ),
            ]
        yield n, age, lines
