"""The same fictional customer base across translations, with reserved mail domains."""

from random import Random
from unicodedata import normalize

from identities import IDENTITIES, ROSTER

GIVEN = """Mara Rafael Như Khoa Greta Salim Robin Jules Olivia Nils Tessa Kiara Yann
Felix Hà Maya Emil Bruno Malin Chen René Maia Olga Huy Joris Lotte Eva Selma An
Linus Deniz Minh Joana Ida Fabio Clara Kim Matteo Sofia Max Oskar Paolo Julie
Yara Nina Julian Amina Caro Vinh Sasha Leona Ben Hạnh Theo Karl Julia Bo Erik
Linh Rosa Alex Ilse Samira Mia Boris Henrik Duy Jona Lia Juri Leon Grace Hannah
Bảo Nora Jakob Nam Anton Melina Niko Ngọc Louis Sophie Elena Arun Liên Leo Eric
Ines Lasse Maja Vân Theo Ánh Jule Nora Jana Elias Noah Lara Vy Khôi Amelie
Luis Jonas Frida Anja Mira Tâm Armin Isabel Thảo Silas Amira David Zoë Iris
Layla Owen Mai Simon Alma Pablo Finn Mina Oanh Lucien Oliver Jan Lâm Ken""".split()

# Story dialogue addresses these buyers by their given names.
CAST = {
    40: "Ada",
    41: "Elin",
    42: "Noa",
    43: "Luca",
    44: "Lena",
    45: "Milo",
    1200: "Ada",
    1201: "Elin",
    1202: "Noa",
    1208: "Sina",
    1209: "Kai",
    1210: "Mira",
    1226: "Edda",
    1271: "Jasmin",
    1331: "Toni",
}

STEMS = """Alder Ash Beck Bell Birch Black Brad Brook Clay Cole Dale Dart East Fair Fern Field
Fleet Ford Glen Gold Green Grey Hart Haw Hazel Hill Kings Lake Lang Lin Lock March North Oak
Park Red Ridge Rock Rose Sand Shaw Silver South Spring Stone Thor Thorn West White Wood York
Hain Lind Falk Reit Roth Stein Dorn Kirch Berg Born Wald Heid Eichen Erlen Birken
Rosen Sonnen Winter Sommer Linden Hirsch Stern Moor Wiesen Hagen Kron Fels Auen
Klein Neu Schwan Tief Grun Birk Kalt Almen Ried Tal Lichten Hohen Eschen Korn
Eber Eichen Ober Wind Amsel Rain See Lenz Elsen Wild Holzen Weiden""".split()
ENDS = """bach berg born brock burg dahl feld heim hof holm horst kamp land mann mark
meier meyer ner rich sen stein tal thal wald weg weiler werk witz baum brink er au""".split()
ENGLISH = """brook burn bury by dale den fall field ford ham hill holt hurst ing land ley
lin low man mill more port ridge shaw son stone ton way well wick wood worth""".split()
FAMILIES = sorted({root + end for i, root in enumerate(STEMS) for end in (ENGLISH if i < 51 else ENDS)})
Random(71423).shuffle(FAMILIES)


def synthetic_name(n, locale="en"):
    if locale == "vi":
        return ROSTER[n][0]
    return CAST.get(n, GIVEN[n % len(GIVEN)]) + " " + FAMILIES[n]


def mailbox(name, account):
    local = IDENTITIES.get(name, {}).get("mailbox")
    if not local:
        local = normalize("NFKD", name).encode("ascii", "ignore").decode().lower().replace(" ", ".")
    return local + "@" + account["domain"]


SECTORS = [
    (
        "manufacturing",
        "Precision parts for packaging machines|Präzisionsteile für Verpackungsmaschinen|Linh kiện chính xác cho máy đóng gói",
        "Machine builders|Maschinenbau|Chế tạo máy",
    ),
    (
        "it_services",
        "Managed cloud operations for hospitals|Cloud-Betrieb für Krankenhäuser|Vận hành đám mây cho bệnh viện",
        "Healthcare|Gesundheitswesen|Y tế",
    ),
    (
        "software",
        "Shift planning software for retailers|Schichtplanung für den Einzelhandel|Phần mềm xếp ca cho chuỗi bán lẻ",
        "Retail|Einzelhandel|Bán lẻ",
    ),
    (
        "legal_professional_services",
        "Recruitment for engineering teams|Personalvermittlung für technische Berufe|Tuyển dụng kỹ sư",
        "Engineering|Ingenieurbüros|Kỹ thuật",
    ),
    (
        "financial_services",
        "Credit checks for equipment leasing|Bonitätsprüfung für Maschinenleasing|Thẩm định tín dụng cho thuê máy móc",
        "Leasing|Leasing|Cho thuê tài chính",
    ),
    (
        "consumer_goods_retail",
        "Spare parts for workshop equipment|Ersatzteile für Werkstattausrüstung|Phụ tùng thiết bị nhà xưởng",
        "Repair shops|Werkstätten|Xưởng sửa chữa",
    ),
    (
        "legal_professional_services",
        "Market entry research for exporters|Marktanalysen für den Export|Nghiên cứu thị trường xuất khẩu",
        "Export|Exportwirtschaft|Xuất khẩu",
    ),
    (
        "logistics_transport",
        "Refrigerated freight for food producers|Kühltransporte für Lebensmittelhersteller|Vận tải lạnh cho nhà sản xuất thực phẩm",
        "Food production|Lebensmittelproduktion|Sản xuất thực phẩm",
    ),
]


VIETNAMESE_STREETS = {
    "Hà Nội": ["Trần Duy Hưng", "Lê Văn Lương", "Nguyễn Chí Thanh", "Kim Mã", "Xã Đàn", "Láng Hạ", "Duy Tân"],
    "Đà Nẵng": ["Nguyễn Văn Linh", "Bạch Đằng", "Điện Biên Phủ", "Lê Duẩn", "Trần Phú", "Núi Thành"],
    "Huế": ["Hùng Vương", "Lê Lợi", "Nguyễn Huệ", "Trần Hưng Đạo", "Bà Triệu"],
    "Hải Phòng": ["Lạch Tray", "Lê Hồng Phong", "Trần Nguyên Hãn", "Tô Hiệu", "Văn Cao"],
    "Cần Thơ": ["Mậu Thân", "Nguyễn Trãi", "Võ Văn Kiệt", "Nguyễn Văn Cừ", "Lý Tự Trọng"],
    "Nha Trang": ["Lê Thánh Tôn", "Thái Nguyên", "Yersin", "Nguyễn Thiện Thuật", "Hoàng Hoa Thám"],
    "TP.HCM": ["Nguyễn Thị Minh Khai", "Võ Văn Tần", "Cộng Hòa", "Nguyễn Văn Trỗi", "Xô Viết Nghệ Tĩnh"],
}


def profile(i, sector, brand, locale, tr):
    country, cities, street, suffix = {
        "de": (
            "DE",
            ["Leipzig", "Hamburg", "Bremen", "Berlin", "Köln", "Dresden", "Stuttgart"],
            "Wiesenbogen",
            "GmbH",
        ),
        "en": (
            "GB",
            ["Leeds", "London", "York", "Bristol", "Glasgow", "Manchester", "Cardiff"],
            "Larch Quay",
            "Ltd",
        ),
        "vi": ("VN", list(VIETNAMESE_STREETS), None, None),
    }[locale]
    city = cities[i % len(cities)]
    code, offering, market = SECTORS[sector]
    year = 1979 + (i * 13) % 42
    if locale == "vi":
        streets = VIETNAMESE_STREETS[city]
        street = streets[i // len(cities) % len(streets)]
    address = f"{street} {i + 2}" if locale == "de" else f"{i + 2} {street}"
    return dict(
        code=code,
        legal_name=f"Công ty TNHH {brand}" if locale == "vi" else f"{brand} {suffix}",
        size_band=["11-50", "51-200", "201-500", "501-1000", "1001-5000"][i % 5],
        address=dict(city=city, line1=address, country=country),
        description=tr(
            "{service}. Based in {city} since {year}.|{service}. Seit {year} in {city} ansässig.|{service}. Hoạt động tại {city} từ năm {year}."
        ).format(service=tr(offering), year=year, city=city),
        facts=[
            ("company", "founded_year", str(year)),
            ("offering", "service", tr(offering)),
            ("market", "served_industry", tr(market)),
        ],
    )
