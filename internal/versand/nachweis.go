package versand

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
	"github.com/Sorry4Nothing/stellwerk/internal/store"
)

// Nachweis der Arbeitsbemühungen (docs/entscheide/007): Stellwerk stellt die Angaben bereit, übertragen und abhaken
// tut der Nutzer. Es gibt hier keinen Aufruf nach aussen.

// nachweisFrist: bis zu diesem Tag des Folgemonats muss der Nachweis eingereicht sein (Art. 26 Abs. 2 AVIV). Fällt er
// auf ein Wochenende, verlängert das Gesetz bis zum nächsten Werktag. Der Job-Room übermittelt aber immer am 5.
const nachweisFrist = 5

const (
	maxNachweisFeld = 200
	maxNachweisLink = 2000
)

var (
	// keinePerson: Mail, Webadresse oder Telefonnummer. Im Kontakt einer Stelle steht oft so etwas statt eines Namens.
	keinePerson = regexp.MustCompile(`@|://|(?i:www\.)|[\pL\d-]\.[a-z]{2,}|\d(?:[\s\p{Z}./()'–-]*\d){5,}`)
	plz         = regexp.MustCompile(`\d{4}`)
)

var formNamen = map[string]string{
	model.FormElektronisch: "elektronisch", model.FormBrieflich: "brieflich",
	model.FormPersoenlich: "persönlich", model.FormTelefonisch: "telefonisch",
}

func (d *Dienst) nachweisAktiv(ctx context.Context) bool { return d.Nachweis != nil && d.Nachweis(ctx) }

func (d *Dienst) nachweisStand(ctx context.Context, von time.Time) (model.NachweisStand, error) {
	bis := von.AddDate(0, 1, 0)
	verschickt, uebertragen, err := d.Store.VersandZaehlen(ctx, von, bis)
	return model.NachweisStand{Monat: von.Format("2006-01"), Verschickt: verschickt, Uebertragen: uebertragen,
		Frist: bis.AddDate(0, 0, nachweisFrist-1).Format(time.DateOnly)}, err
}

// NachweisMonat liefert alle Bewerbungen eines Monats (JJJJ-MM, leer = der laufende) mit den Feldern des Job-Rooms.
func (d *Dienst) NachweisMonat(ctx context.Context, monat string) (model.NachweisMonat, error) {
	out := model.NachweisMonat{Aktiv: d.nachweisAktiv(ctx), Eintraege: []model.NachweisEintrag{}, Ungezaehlte: []model.NachweisUngezaehlt{}}
	if monat == "" {
		monat = d.jetzt().In(d.Zone).Format("2006-01")
	}
	von, err := time.ParseInLocation("2006-01", monat, d.Zone)
	if err != nil {
		return out, ungueltig("Monat ungültig, erwartet JJJJ-MM")
	}
	if out.NachweisStand, err = d.nachweisStand(ctx, von); err != nil {
		return out, err
	}
	if d.Ziel != nil {
		out.Ziel = d.Ziel(ctx)
	}
	bis := von.AddDate(0, 1, 0)
	zeilen, err := d.Store.NachweisListe(ctx, von, bis)
	if err != nil {
		return out, err
	}
	for _, z := range zeilen {
		out.Eintraege = append(out.Eintraege, nachweisEintrag(z, d.Zone))
	}
	offen, err := d.Store.NachweisUngezaehlte(ctx, von, bis)
	if err != nil {
		return out, err
	}
	for _, j := range offen {
		out.Ungezaehlte = append(out.Ungezaehlte, model.NachweisUngezaehlt{JobID: j.ID, Titel: j.Titel, Firma: j.Firma, Datum: j.BeworbenAm.In(d.Zone).Format(time.DateOnly)})
	}
	return out, nil
}

// nachweisEintrag füllt die Felder: was der Nutzer sagte, sonst was die Stelle sicher hergibt. Der Rest steht in Fehlt.
func nachweisEintrag(z model.NachweisZeile, zone *time.Location) model.NachweisEintrag {
	a := z.Angaben
	oder := func(p *string, sonst string) string {
		if p != nil {
			return *p
		}
		return sonst
	}
	person := z.Kontakt
	if keinePerson.MatchString(person) {
		person = ""
	}
	e := model.NachweisEintrag{
		JobID: z.JobID, Datum: z.Am.In(zone).Format(time.DateOnly), VonHand: z.VonHand, Form: z.Form, Firma: z.Firma, Titel: z.Titel,
		Strasse: oder(a.Strasse, ""), PlzOrt: oder(a.PlzOrt, z.Ort), Kontaktperson: oder(a.Kontaktperson, person), Telefon: oder(a.Telefon, ""),
		ZuweisungRAV: a.ZuweisungRAV, Pensum: oder(a.Pensum, pensumArt(z.PensumMin, z.PensumMax)), Ergebnis: "offen",
		Absagegrund: oder(a.Absagegrund, ""), Fehlt: []string{}, Zustand: z.Zustand, Grund: z.Grund, UebertragenAm: z.UebertragenAm,
	}
	if !z.VonHand {
		e.Form = model.FormElektronisch
	}
	var email, link string
	switch z.Weg.Art {
	case model.WegMail:
		email = z.Weg.Adresse
	case model.WegFormular:
		link = z.Weg.Adresse
	}
	e.Email, e.Link = oder(a.Email, email), oder(a.Link, link)
	switch z.Status {
	case model.StatusGespraech:
		e.Ergebnis = "gespraech"
	case model.StatusZusage:
		e.Ergebnis = "anstellung"
	case model.StatusAbsage:
		e.Ergebnis = "absage"
	}
	for _, f := range []struct {
		name  string
		fehlt bool
	}{
		{"firma", e.Firma == ""}, {"strasse", e.Strasse == ""}, {"plz_ort", !plz.MatchString(e.PlzOrt)},
		{"email", e.Form == model.FormElektronisch && e.Email == "" && e.Link == ""},
		{"telefon", e.Form == model.FormTelefonisch && e.Telefon == ""},
		{"zuweisung_rav", e.ZuweisungRAV == nil}, {"pensum", e.Pensum == ""},
	} {
		if f.fehlt {
			e.Fehlt = append(e.Fehlt, f.name)
		}
	}
	return e
}

// pensumArt ist nur eindeutig, wenn das Inserat es ist: bei «80–100 %» weiss nur der Nutzer, worauf er sich bewarb.
func pensumArt(min, max int) string {
	switch {
	case min == 100 && max == 100:
		return "vollzeit"
	case max > 0 && max < 100:
		return "teilzeit"
	}
	return ""
}

func (d *Dienst) nachweisFehler(ctx context.Context, tun func() error) error {
	if !d.nachweisAktiv(ctx) {
		return konflikt("Der Nachweis ist ausgeschaltet. Schalte ihn in den Einstellungen ein.")
	}
	err := tun()
	switch {
	case errors.Is(err, store.ErrVersandLaeuft):
		return konflikt("Stellwerk hat diese Bewerbung verschickt, geplant, oder der Versand ist unklar. Schau beim Versand nach.")
	case errors.Is(err, store.ErrNachweisUebertragen):
		return konflikt("Diese Bewerbung ist als übertragen abgehakt. Setz sie zuerst zurück auf offen.")
	case errors.Is(err, store.ErrNichtVerschickt):
		return konflikt("Diese Bewerbung zählt noch nicht als verschickt.")
	}
	return err
}

// NachweisVonHand trägt eine selbst verschickte Bewerbung nach. Ein leeres Datum nimmt die Angabe zurück.
func (d *Dienst) NachweisVonHand(ctx context.Context, jobID int64, datum, form string) error {
	return d.nachweisFehler(ctx, func() error {
		if datum == "" && form == "" {
			return d.Store.NachweisVonHand(ctx, jobID, nil, "", "")
		}
		if formNamen[form] == "" {
			return ungueltig("Sag, wie du dich beworben hast.")
		}
		am, err := time.ParseInLocation(time.DateOnly+" 15", datum+" 12", d.Zone)
		if err != nil {
			return ungueltig("Datum ungültig")
		}
		heute := d.jetzt().In(d.Zone)
		if am.Format(time.DateOnly) > heute.Format(time.DateOnly) {
			return ungueltig("Das Datum liegt in der Zukunft. Trag den Tag ein, an dem du die Bewerbung verschickt hast.")
		}
		if am.Before(heute.AddDate(-1, 0, 0)) {
			return ungueltig("Das Datum liegt mehr als ein Jahr zurück. Prüf die Jahreszahl.")
		}
		return d.Store.NachweisVonHand(ctx, jobID, &am, form, "Von Hand verschickt am "+am.Format("2.1.2006")+", "+formNamen[form])
	})
}

// NachweisErgaenzen speichert die Angaben, die Stellwerk nicht kennt. Was nil ist, bleibt.
func (d *Dienst) NachweisErgaenzen(ctx context.Context, jobID int64, a model.NachweisAngaben) error {
	return d.nachweisFehler(ctx, func() error {
		for _, f := range []struct {
			name string
			wert *string
			max  int
		}{
			{"Strasse und Nr.", a.Strasse, maxNachweisFeld}, {"PLZ und Ort", a.PlzOrt, maxNachweisFeld}, {"Kontaktperson", a.Kontaktperson, maxNachweisFeld},
			{"E-Mail", a.Email, maxNachweisFeld}, {"Link zum Online-Formular", a.Link, maxNachweisLink}, {"Telefonnummer", a.Telefon, maxNachweisFeld},
			{"Absagegrund", a.Absagegrund, maxNachweisFeld},
		} {
			if f.wert == nil {
				continue
			}
			*f.wert = strings.TrimSpace(*f.wert)
			if utf8.RuneCountInString(*f.wert) > f.max {
				return ungueltig(fmt.Sprintf("«%s» ist zu lang, höchstens %d Zeichen", f.name, f.max))
			}
			if strings.ContainsFunc(*f.wert, unicode.IsControl) {
				return ungueltig(fmt.Sprintf("«%s» darf keine Zeilenumbrüche oder Steuerzeichen enthalten", f.name))
			}
		}
		if a.Email != nil && *a.Email != "" && !model.MailGueltig(*a.Email) {
			return ungueltig("E-Mail-Adresse ungültig")
		}
		if a.Link != nil && *a.Link != "" {
			if u, err := url.Parse(*a.Link); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
				return ungueltig("Link ungültig, erwartet https://…")
			}
		}
		if a.Pensum != nil && *a.Pensum != "vollzeit" && *a.Pensum != "teilzeit" {
			return ungueltig("Pensum muss vollzeit oder teilzeit sein")
		}
		return d.Store.NachweisErgaenzen(ctx, jobID, a)
	})
}

// NachweisZustand hält fest, was der Nutzer im Job-Room getan hat.
func (d *Dienst) NachweisZustand(ctx context.Context, jobID int64, zustand, grund string) error {
	return d.nachweisFehler(ctx, func() error {
		switch zustand {
		case model.NachweisOffen, model.NachweisUebertragen:
			grund = ""
		case model.NachweisFehlgeschlagen:
			grund = kuerzen(einzeilig(grund), maxNachweisFeld)
		default:
			return ungueltig("Stand ungültig")
		}
		return d.Store.NachweisZustand(ctx, jobID, zustand, grund)
	})
}
