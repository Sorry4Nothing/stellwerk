// Liest Felder, Knöpfe und Formulare eines Rahmens. Verändert die Seite nicht.
// Ergebnis: {lage: einfache Daten, elemente: Felder, knoepfe: Knöpfe}
() => {
  const MAX_TEXT = 500;
  const kurz = (s) => String(s || "").replace(/\s+/g, " ").trim().slice(0, MAX_TEXT);

  const alle = [];
  const sammeln = (wurzel) => {
    for (const el of wurzel.querySelectorAll("*")) {
      alle.push(el);
      if (el.shadowRoot) sammeln(el.shadowRoot);
    }
  };
  sammeln(document);

  // Auch versteckte Fallen für Roboter (aus dem Bild geschoben, 0 Pixel gross) gelten als unsichtbar.
  const sichtbar = (el) => {
    if (!el || !el.checkVisibility({ opacityProperty: true, visibilityProperty: true })) return false;
    const r = el.getBoundingClientRect();
    if (r.width < 2 || r.height < 2 || r.right + scrollX <= 0 || r.bottom + scrollY <= 0) return false;
    for (let e = el; e; e = e.parentElement) {
      if (e.getAttribute("aria-hidden") === "true") return false;
      const b = e.getBoundingClientRect();
      if ((b.width < 2 || b.height < 2) && getComputedStyle(e).overflow !== "visible") return false;
    }
    return true;
  };

  const textVon = (el) => {
    if (!el) return "";
    const kopie = el.cloneNode(true);
    for (const weg of kopie.querySelectorAll("input,select,textarea,script,style,button,noscript")) weg.remove();
    return kurz(kopie.textContent);
  };
  const perId = (el, attribut) =>
    (el.getAttribute(attribut) || "").split(/\s+/).filter(Boolean)
      .map((id) => el.getRootNode().getElementById(id)).filter(Boolean);
  const labels = (el) => [...(el.labels || []), ...perId(el, "aria-labelledby")];
  const labelText = (el) => {
    const l = labels(el);
    return kurz(l.map(textVon).filter(Boolean).join(" ")) || kurz(el.getAttribute("aria-label"));
  };
  const beschriftung = (el) => {
    const t = labelText(el) || kurz(el.title) || kurz(el.placeholder);
    if (t) return t;
    const nachbar = el.type === "checkbox" ? el.nextElementSibling : el.previousElementSibling;
    if (nachbar && !nachbar.matches("input,select,textarea")) {
      const n = textVon(nachbar);
      if (n) return n;
    }
    const eltern = el.parentElement;
    if (eltern && eltern.querySelectorAll("input,select,textarea").length === 1) {
      const n = textVon(eltern);
      if (n) return n;
    }
    return kurz(el.name || el.id);
  };
  const gruppenText = (liste) => {
    const rahmen = liste[0].closest("fieldset,[role=radiogroup],[role=group]");
    if (rahmen) {
      const legende = rahmen.querySelector("legend");
      const t = (legende && textVon(legende)) || labelText(rahmen);
      if (t) return t;
    }
    let e = liste[0].parentElement;
    while (e && !liste.every((x) => e.contains(x))) e = e.parentElement;
    const davor = e && e.previousElementSibling;
    return (davor && !davor.querySelector("input,select,textarea") && textVon(davor)) || kurz(liste[0].name);
  };
  const linkVon = (el) => {
    const orte = labels(el);
    const eltern = el.parentElement;
    if (eltern && eltern.querySelectorAll("input,select,textarea").length === 1) orte.push(eltern);
    for (const ort of orte) {
      const a = ort.querySelector("a[href]");
      if (a && /^https?:$/.test(a.protocol)) return a.href.slice(0, 2000);
    }
    return "";
  };

  const formulare = [...alle.filter((e) => e.localName === "form")];
  const formVon = (el) => formulare.indexOf(el.form || el.closest("form"));
  const suche = (el) => el.type === "search" || !!el.closest("[role=search]");

  const elemente = [];
  const felder = [];
  const radios = new Map();
  let login = false;
  const nichtBedienbar = [];
  const verborgenPflicht = [];

  for (const el of alle) {
    const rolle = el.getAttribute("role");
    const eingabe = ["input", "select", "textarea"].includes(el.localName);
    if (!eingabe) {
      const eigenes = ["combobox", "listbox", "textbox", "slider", "spinbutton", "checkbox", "radio", "switch"].includes(rolle)
        || ["", "true"].includes(el.getAttribute("contenteditable"));
      if (eigenes && sichtbar(el) && !el.querySelector("input,select,textarea")) nichtBedienbar.push(formVon(el));
      continue;
    }
    const typ = el.localName === "input" ? el.type : el.localName;
    if (["hidden", "submit", "button", "image", "reset"].includes(typ) || el.disabled || suche(el)) continue;

    const wahl = typ === "checkbox" || typ === "radio";
    // Datei-Felder, Häkchen und Radios sind oft versteckt und werden über ihr Label bedient.
    const da = sichtbar(el) || ((wahl || typ === "file")
      && ([...(el.labels || [])].some(sichtbar) || (typ === "file" && sichtbar(el.parentElement))));
    if (!da) {
      if (el.required && !el.validity.valid) verborgenPflicht.push(formVon(el));
      continue;
    }
    if (typ === "password") { login = true; felder.push({ typ, form: formVon(el), name: "", kennung: "", beschriftung: "" }); elemente.push(el); continue; }
    if (rolle === "combobox" || ["list", "both"].includes(el.getAttribute("aria-autocomplete"))) nichtBedienbar.push(formVon(el));

    if (typ === "radio") {
      const schluessel = formVon(el) + "|" + (el.name || el.id);
      if (!radios.has(schluessel)) radios.set(schluessel, []);
      radios.get(schluessel).push(el);
      if (radios.get(schluessel).length > 1) continue;
      felder.push({ typ, form: formVon(el), radio: schluessel });
      elemente.push(null);
      continue;
    }
    const text = beschriftung(el);
    const f = {
      typ, form: formVon(el), name: kurz(el.name), kennung: kurz(el.id), beschriftung: text,
      autocomplete: kurz(el.getAttribute("autocomplete")).toLowerCase(),
      pflicht: el.required || el.getAttribute("aria-required") === "true" || /\*/.test(text),
      nurLesen: !!el.readOnly, gueltig: el.validity.valid, link: "", optionen: [], wert: "",
      maxLaenge: el.maxLength > 0 ? el.maxLength : 0,
    };
    if (typ === "checkbox") {
      f.wert = el.checked ? "ja" : "";
      f.wahlwert = kurz(el.getAttribute("value"));
      f.link = linkVon(el);
    } else if (typ === "select") {
      f.optionen = [...el.options].map((o, stelle) => ({ stelle, text: kurz(o.label || o.text), leer: o.value === "" || o.disabled }));
      const o = el.selectedOptions[0];
      f.wert = o && o.value !== "" ? kurz(o.label || o.text) : "";
    } else if (typ === "file") {
      f.wert = [...el.files].map((d) => d.name).join(", ");
      f.mehrere = el.multiple;
      f.annahme = kurz(el.accept).toLowerCase();
    } else {
      f.wert = String(el.value).slice(0, 20000);
    }
    felder.push(f);
    elemente.push(el);
  }

  felder.forEach((f, i) => {
    if (f.typ !== "radio") return;
    const liste = radios.get(f.radio);
    elemente[i] = liste;
    const gewaehlt = liste.find((r) => r.checked);
    const text = gruppenText(liste);
    const option = (r) => labelText(r) || (r.nextElementSibling && textVon(r.nextElementSibling)) || kurz(r.value);
    Object.assign(f, {
      name: kurz(liste[0].name), kennung: kurz(liste[0].id), beschriftung: text, autocomplete: "",
      pflicht: liste.some((r) => r.required) || /\*/.test(text)
        || !!liste[0].closest("[role=radiogroup][aria-required=true]"),
      nurLesen: false, gueltig: liste[0].validity.valid, link: "", maxLaenge: 0,
      optionen: liste.map((r, stelle) => ({ stelle, text: option(r), leer: false })),
      wert: gewaehlt ? option(gewaehlt) : "",
    });
    delete f.radio;
  });

  const knoepfe = alle.filter((e) => e.matches("button,input[type=submit],input[type=button],input[type=image],[role=button]")
    && !e.disabled && e.getAttribute("aria-disabled") !== "true" && sichtbar(e));
  const captcha = alle.some((e) =>
    e.matches(".g-recaptcha,.h-captcha,.cf-turnstile,.frc-captcha,[data-sitekey],[name=g-recaptcha-response],[name=h-captcha-response],[name=cf-turnstile-response]")
    || (e.matches("input,img,iframe,canvas") && sichtbar(e)
      && /captcha/i.test([e.id, e.name, e.className, e.alt, e.title, e.src].filter((x) => typeof x === "string").join(" "))));

  return {
    lage: {
      herkunft: self.origin,
      titel: kurz(document.title),
      text: String(document.body ? document.body.innerText : "").slice(0, 200000),
      login, captcha, nichtBedienbar, verborgenPflicht, felder,
      formulare: formulare.map((f) => ({
        // getAttribute: ein Feld namens «action» würde f.action überdecken.
        ziel: new URL(f.getAttribute("action") || "", document.baseURI).href,
        fenster: f.getAttribute("target") || "",
        ohnePruefung: f.hasAttribute("novalidate"),
      })),
      knoepfe: knoepfe.map((k) => ({
        form: formVon(k),
        text: kurz(k.getAttribute("aria-label") || k.innerText || k.value || k.alt || k.title),
        ziel: k.hasAttribute("formaction") ? new URL(k.getAttribute("formaction"), document.baseURI).href : "",
        fenster: k.getAttribute("formtarget") || "",
      })),
    },
    elemente,
    knoepfe,
  };
}
