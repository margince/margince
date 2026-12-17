#!/usr/bin/env python3
"""leak-check.py <private-dir>... -- <shared-dir>...: fails when a shared file repeats a name, mail domain, amount or
sentence of the private set. It prints only the kind, the count and the file, so its output is safe to share; --show
prints the repeated words too, for use on this machine only."""
import pathlib, re, sys
args = [a for a in sys.argv[1:] if a != "--show"]; cut = args.index("--")
def text(dirs): return {p: p.read_text(errors="ignore").replace("\\n", "\n") for d in dirs for p in pathlib.Path(d).rglob("*") if p.is_file() and p.stat().st_size < 40e6}
CAP = r"[A-ZÀ-ÝĐ][a-zà-ÿđḀ-ỿ]{2,}"
def words(t): return re.findall(r"\w+", t.lower())
KINDS = {
    "two names together": lambda t: set(re.findall(rf"\b{CAP} {CAP}\b", t)),
    "mail or web domain": lambda t: {d.lower() for d in re.findall(r"(?:@|www\.)([\w-]+(?:\.[\w-]+)+)", t)},
    "amount": lambda t: set(re.findall(r"\b\d{4,}\.\d{2} [A-Z]{3}\b", t)),
    "phone": lambda t: {re.sub(r"\D", "", n) for n in re.findall(r"\+\d[\d ()/-]{8,}\d", t)},
    "eight words in a row": lambda t: (lambda w: {" ".join(w[i:i+8]) for i in range(len(w) - 7)})(words(t)),
    "company or contact": lambda t: {v for v in re.findall(r"(?:company|contact|counterparty)\W+((?:[A-ZÀ-ÝĐ][\w'&.-]* ?){1,4})", t) for v in [v.strip()] if len(v) > 4},
    "record id": lambda t: set(re.findall(r"[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}", t)),
}
# Ordinary words that any business mail holds. Each one was read by a person before it came here.
ORDINARY = {'Deal Room', 'Guten Tag', 'Nächste Schritte', 'Nächster Schritt', 'Die Preise', 'Die Ursache', 'Ihr Team'}
private = text(args[:cut]); shared = text(args[cut+1:]); bad = 0
print(f"{len(private)} private files, {len(shared)} shared files")
for kind, find in KINDS.items():
    known = set().union(*(find(t) for t in private.values()))
    hits = {p: (find(t) & known) - ORDINARY for p, t in shared.items()}
    n = sorted(set().union(*hits.values())); bad += len(n)
    print(f"{kind}: {len(known)} in the private set, {len(n)} repeated", *([n] if "--show" in sys.argv and n else []))
sys.exit(bool(bad))
