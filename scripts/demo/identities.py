"""Vietnamese identities with their gender, and how each edition addresses them."""

from itertools import product
from random import Random
from unicodedata import combining, normalize

FAMILIES = "Nguyễn Trần Lê Phạm Hoàng Huỳnh Phan Vũ Võ Đặng Bùi Đỗ Hồ Ngô Dương Lý Trương".split()
MIDDLES = {
    "m": "Văn Hữu Đức Minh Quang Gia Hoàng Quốc Xuân Anh Trọng Tuấn Công Bá".split(),
    "f": "Thị Ngọc Thu Thanh Bảo Khánh Phương Thùy Diệu Hoài Quỳnh Kim Hồng Mỹ".split(),
}
GIVEN = {
    "m": """Nam Huy Khoa Long Phúc Khang Đạt Kiên Tùng Sơn Hải Dũng Bách Lâm Thịnh
    Vinh Trí Nghĩa Quân Hiếu Cường Toàn Thắng Duy Tiến Hưng Lộc Nhân Phong Khôi""".split(),
    "f": """Ngọc Linh Trang Hà Hương Lan Thảo Vy Nhi Hân Quyên Yến Hạnh Loan Nga
    Giang Chi My Nhung Oanh Diệp Trâm Uyên Ly Châu Thư Ngân Tuyết Vân Dung""".split(),
}
# Combinations that would name somebody the public knows.
PUBLIC_FIGURES = {
    "Bùi Tiến Dũng", "Đỗ Hùng Dũng", "Hồ Ngọc Hà", "Lê Công Vinh", "Lê Đức Anh", "Ngô Bảo Châu",
    "Ngô Thanh Vân", "Ngô Xuân Lịch", "Nguyễn Anh Tuấn", "Nguyễn Công Phượng", "Nguyễn Hoàng Anh",
    "Nguyễn Minh Triết", "Nguyễn Phương Linh", "Nguyễn Quang Hải", "Nguyễn Thanh Nghị",
    "Nguyễn Thanh Tùng", "Nguyễn Thị Kim Ngân", "Nguyễn Xuân Phúc", "Phạm Bình Minh",
    "Phan Văn Giang", "Trần Đại Quang", "Trần Tuấn Anh", "Vũ Đức Đam",
}  # fmt: skip

# The buyers whom stories and tasks call by name, at their slot in the shared cast.
CAST = {
    40: ("Trần", "Bảo", "Ngọc", "f"),
    41: ("Lê", "Hoàng", "Nam", "m"),
    42: ("Phạm", "Thu", "Hà", "f"),
    43: ("Phạm", "Gia", "Huy", "m"),
    44: ("Đỗ", "Khánh", "Linh", "f"),
    45: ("Vũ", "Đức", "Khang", "m"),
    1200: ("Nguyễn", "Minh", "Ngọc", "f"),
    1201: ("Bùi", "Quốc", "Nam", "m"),
    1202: ("Đặng", "Thanh", "Hà", "f"),
    1208: ("Hoàng", "Mai", "Trang", "f"),
    1209: ("Ngô", "Tuấn", "Kiên", "m"),
    1210: ("Dương", "Thùy", "Dung", "f"),
    1226: ("Lý", "Phương", "Thảo", "f"),
    1271: ("Hồ", "Hải", "Yến", "f"),
    1331: ("Trương", "Văn", "Phúc", "m"),
}
# A few foreigners, each with a fully foreign name.
FOREIGN = {
    150: ("Martin", "Keller", "m"),
    420: ("Sophie", "Laurent", "f"),
    760: ("Daniel", "Novak", "m"),
    1650: ("Emma", "Lindqvist", "f"),
    1900: ("Peter", "Hallberg", "m"),
    2112: ("Laura", "Bennett", "f"),
}


def ascii_words(text):
    plain = normalize("NFKD", text.replace("Đ", "D").replace("đ", "d"))
    return "".join(c for c in plain if not combining(c)).lower().split()


def _vietnamese(family, middle, given, gender):
    full = f"{family} {middle} {given}"
    *_, surname, forename = ascii_words(full)
    mailbox = surname + forename + "." + ascii_words(family)[0]
    return full, dict(given=given, rest=f"{family} {middle}", gender=gender, mailbox=mailbox)


def _roster():
    cast = {slot: _vietnamese(*parts) for slot, parts in CAST.items()}
    foreign = {
        slot: (f"{given} {family}", dict(given=given, rest=family, gender=gender, mailbox=None))
        for slot, (given, family, gender) in FOREIGN.items()
    }
    combos = [
        _vietnamese(family, middle, given, gender)
        for gender in ("m", "f")
        for family, middle, given in product(FAMILIES, MIDDLES[gender], GIVEN[gender])
        if middle != given
    ]
    Random(71423).shuffle(combos)
    # Mailboxes drop the diacritics, so two spellings of one address count as one mailbox.
    taken = {identity["mailbox"] for _, identity in cast.values()}
    pool = []
    for full, identity in combos:
        if identity["mailbox"] not in taken and full not in PUBLIC_FIGURES:
            taken.add(identity["mailbox"])
            pool.append((full, identity))
    roster = {**dict(enumerate(pool[:2500])), **cast, **foreign}
    return roster, {full: identity for full, identity in roster.values()}


ROSTER, IDENTITIES = _roster()


def first_last(locale, full):
    if locale != "vi":
        first, last = full.split()
        return first, last
    return IDENTITIES[full]["given"], IDENTITIES[full]["rest"]


def address(locale, full):
    """How a sentence names someone: Vietnamese adds the form of address to the given name."""
    given = first_last(locale, full)[0]
    if locale != "vi":
        return given
    return ("anh " if IDENTITIES[full]["gender"] == "m" else "chị ") + given
