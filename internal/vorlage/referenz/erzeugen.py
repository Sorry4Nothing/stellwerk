"""Referenz: Daten + Vorlage -> PDF. Aufruf: python erzeugen.py <daten.json> <brief.json|-> <foto.png> <zielordner>"""
import json, pathlib, shutil, sys, tempfile
from jinja2 import Environment, FileSystemLoader, StrictUndefined
from playwright.sync_api import sync_playwright

HIER = pathlib.Path(__file__).parent
GETEILT = HIER.parent  # Schriften und CSS liegen nur einmal im Repo
SEITE = 297 * 96 / 25.4

def main(daten, brief, foto, ziel):
    d = json.loads(pathlib.Path(daten).read_text("utf-8"))
    d["brief"] = None if brief == "-" else json.loads(pathlib.Path(brief).read_text("utf-8"))
    d["foto"] = "foto.png"
    env = Environment(loader=FileSystemLoader(HIER), autoescape=True, undefined=StrictUndefined)
    ziel = pathlib.Path(ziel); ziel.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as t, sync_playwright() as p:
        t = pathlib.Path(t)
        shutil.copytree(GETEILT / "schriften", t / "schriften"); shutil.copy(GETEILT / "bewerbung.css", t); shutil.copy(foto, t / "foto.png")
        b = p.chromium.launch(); s = b.new_page()
        teile = {"Bewerbung": ("bewerbung.html.j2", d), "Lebenslauf": ("bewerbung.html.j2", {**d, "brief": None}), "Lebenslauf_einspaltig": ("einspaltig.html.j2", d)}
        if d["brief"]: teile["Anschreiben"] = ("bewerbung.html.j2", {**d, "lebenslauf": None})
        for name, (vorlage, werte) in teile.items():
            (t / "x.html").write_text(env.get_template(vorlage).render(**werte), "utf-8")
            s.goto((t / "x.html").as_uri()); s.evaluate("document.fonts.ready")
            # Nichts darf über den Seitenrand oder ins Freizeit-Band laufen.
            fehler = s.evaluate("""() => [...document.querySelectorAll('.seite')].flatMap((s, i) => {
              const o = s.getBoundingClientRect(), mm = y => (y - o.top) * 25.4 / 96, band = s.querySelector('.band');
              const grenze = band ? mm(band.getBoundingClientRect().top) - 4 : 289;
              return [...s.querySelectorAll('.haupt, .brief, .rand > :last-child')].filter(x => mm(x.getBoundingClientRect().bottom) > (x.closest('.rand') ? 290 : grenze)).map(x => `Seite ${i + 1}: ${x.className} zu lang`)})""")
            if fehler: sys.exit("Fehler: " + "; ".join(fehler))
            s.pdf(path=ziel / f"{name}.pdf", prefer_css_page_size=True, print_background=True, tagged=True)
        b.close()

if __name__ == "__main__": main(*sys.argv[1:5])
