"""HTML zu PDF: ein Dokument mit eingebetteter Schrift, ohne Netz und ohne JavaScript aus dem Inhalt."""
import asyncio
import base64
import logging

from playwright.async_api import async_playwright

from formular import aufraeumen, browser_starten

log = logging.getLogger("browser")

# Läuft auch bei abgeschaltetem JavaScript: das sperrt nur Skripte aus dem Inhalt.
# Grenzen und Auswahl wie in internal/vorlage/referenz/erzeugen.py.
_MESSEN = """async () => {
  await document.fonts.ready;
  const schriften = [...document.fonts].map(f => f.status);
  const zu_lang = [...document.querySelectorAll('.seite')].flatMap((s, i) => {
    const o = s.getBoundingClientRect(), mm = y => (y - o.top) * 25.4 / 96, band = s.querySelector('.band');
    const grenze = band ? mm(band.getBoundingClientRect().top) - 4 : 289;
    return [...s.querySelectorAll('.haupt, .brief, .rand > :last-child')]
      .filter(x => mm(x.getBoundingClientRect().bottom) > (x.closest('.rand') ? 290 : grenze))
      .map(x => ({seite: i + 1, teil: x.closest('.rand') ? 'rand' : x.classList.contains('brief') ? 'brief' : 'haupt'}));
  });
  return {schrift: schriften.includes('loaded') && !schriften.includes('error') && !schriften.includes('loading'), zu_lang};
}"""


class Druck:
    def __init__(self, html, zeitlimit, sandbox):
        self.html = html
        self.zeitlimit = zeitlimit
        self.sandbox = sandbox
        self.sauber = True          # False: der Browser liess sich nicht beenden
        self.pw = self.browser = None

    async def drucken(self):
        """Liefert (HTTP-Status, Antwort)."""
        try:
            async with asyncio.timeout(self.zeitlimit):
                return await self._drucken()
        except TimeoutError:
            return 504, {"fehler": "Die Zeit ist abgelaufen"}
        except Exception as e:
            # Nur die Art: Meldungen des Browsers können Inhalt enthalten.
            log.error("PDF gescheitert: %s", type(e).__name__)
            return 500, {"fehler": "Der Browser ist beim PDF gescheitert"}
        finally:
            # Auf einem voll ausgelasteten Rechner braucht das Schliessen über 20 s. Ein Neustart wäre dann falsch.
            self.sauber = await aufraeumen(self.browser and self.browser.close, self.pw and self.pw.stop, limit=30)

    async def _drucken(self):
        self.pw = await async_playwright().start()
        # Der Proxy zeigt auf einen toten Port: auch was an der Route vorbeigeht (Preconnect), kommt nicht ins Netz.
        self.browser = await browser_starten(self.pw, self.sandbox, 9)
        kontext = await self.browser.new_context(
            java_script_enabled=False, offline=True, accept_downloads=False, service_workers="block")
        # data: geht nicht durch die Route. «aborted» lässt die Seite stehen, statt eine Fehlerseite zu zeigen.
        await kontext.route("**/*", lambda route: route.abort("aborted"))
        seite = await kontext.new_page()
        await seite.set_content(self.html)
        mass = await seite.evaluate(_MESSEN)
        if not mass["schrift"]:
            return 422, {"fehler": "Die Schrift lässt sich nicht laden"}
        if mass["zu_lang"]:
            return 200, {"zu_lang": mass["zu_lang"]}
        pdf = await seite.pdf(prefer_css_page_size=True, print_background=True, tagged=True)
        return 200, {"pdf": base64.b64encode(pdf).decode()}
