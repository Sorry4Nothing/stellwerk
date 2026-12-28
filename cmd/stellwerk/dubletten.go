package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
	"github.com/Sorry4Nothing/stellwerk/internal/db"
)

// dublettenPaare ist «stellwerk dubletten-paare»: zeigt die Paare, die die Regeln für gleiche
// Stellen (internal/db/dubletten_titelanfang.go) zusammenfassen würden, und die ähnlichen Paare, die getrennt bleiben (mit Grund).
// Es öffnet die Datenbank nur lesend und ändert nichts. Die Zeilen gehen nach stdout, nie ins Log.
func dublettenPaare(args []string, aus io.Writer) error {
	fs := flag.NewFlagSet("dubletten-paare", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Laden(os.Getenv)
	if err != nil {
		return err
	}
	ctx := context.Background()
	d, err := db.OeffnenNurLesen(ctx, cfg.DBPfad)
	if err != nil {
		return err
	}
	defer d.Close()
	zusammen, getrennt, err := db.TitelanfangPaare(ctx, d)
	if err != nil {
		return err
	}
	fmt.Fprintf(aus, "Würden zusammengefasst (%d). Format: ID kurz, ID lang | Firma | Ort | Titel kurz | Titel lang | Status kurz/lang | Match kurz/lang\n", len(zusammen))
	for _, p := range zusammen {
		fmt.Fprintln(aus, paarZeile(p, ""))
	}
	fmt.Fprintf(aus, "\nBleiben getrennt (%d), mit Grund:\n", len(getrennt))
	for _, p := range getrennt {
		fmt.Fprintln(aus, paarZeile(p, p.Grund))
	}
	if len(zusammen) > 0 {
		fmt.Fprintln(aus, "\nZusammenführen: stellwerk dubletten-zusammenfuehren -paare KURZ:LANG,KURZ:LANG (jede Stelle in höchstens einem Paar)")
	}
	return nil
}

func paarZeile(p db.TitelanfangPaar, grund string) string {
	s := fmt.Sprintf("%d %d | %s | %s | %s | %s | %s/%s | %s/%s", p.Kurz.ID, p.Lang.ID,
		zelle(beide(p.Kurz.Firma, p.Lang.Firma)), zelle(beide(p.Kurz.Ort, p.Lang.Ort)), zelle(p.Kurz.Titel), zelle(p.Lang.Titel),
		p.Kurz.Status, p.Lang.Status, matchText(p.Kurz.Match), matchText(p.Lang.Match))
	if grund != "" {
		s += " | " + zelle(grund)
	}
	return s
}

// beide zeigt eine Angabe einmal, oder beide mit « / », wenn sie verschieden sind.
func beide(kurz, lang string) string {
	switch {
	case kurz == "":
		return lang
	case lang == "" || kurz == lang:
		return kurz
	}
	return kurz + " / " + lang
}

// zelle hält Zeilenumbrüche und «|» aus den Texten heraus, damit eine Stelle eine Zeile bleibt.
func zelle(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "|", "/")), " ")
}

func matchText(m *int) string {
	if m == nil {
		return "-"
	}
	return strconv.Itoa(*m)
}

// dublettenZusammenfuehren ist «stellwerk dubletten-zusammenfuehren -paare 3:95,7:12»: fasst genau die
// genannten Paare zusammen, in einer Transaktion. Ohne -paare gibt es einen Fehler, nie «alle».
func dublettenZusammenfuehren(args []string, aus io.Writer) error {
	fs := flag.NewFlagSet("dubletten-zusammenfuehren", flag.ContinueOnError)
	paareText := fs.String("paare", "", "Paare aus «dubletten-paare», zum Beispiel 3:95,7:12")
	if err := fs.Parse(args); err != nil {
		return err
	}
	paare, err := paareLesen(*paareText)
	if err != nil {
		return err
	}
	cfg, err := config.Laden(os.Getenv)
	if err != nil {
		return err
	}
	ctx := context.Background()
	d, err := db.Oeffnen(ctx, cfg.DBPfad)
	if err != nil {
		return err
	}
	defer d.Close()
	erg, err := db.TitelanfangZusammenfuehren(ctx, d, paare)
	if err != nil {
		return fmt.Errorf("nichts geändert: %w", err)
	}
	for _, z := range erg {
		fmt.Fprintf(aus, "Stelle %d in Stelle %d aufgegangen (%d doppelte Fundorte verworfen)\n", z.Verlierer, z.Gewinner, z.FundorteVerworfen)
	}
	fmt.Fprintf(aus, "%d Paare zusammengefasst.\n", len(erg))
	return nil
}

// paareLesen liest «3:95,7:12».
func paareLesen(s string) ([][2]int64, error) {
	if strings.TrimSpace(s) == "" {
		return nil, errors.New("-paare fehlt, zum Beispiel -paare 3:95,7:12 (nie «alle»; Paare zeigt dubletten-paare)")
	}
	var paare [][2]int64
	for _, t := range strings.Split(s, ",") {
		a, b, ok := strings.Cut(strings.TrimSpace(t), ":")
		x, err1 := strconv.ParseInt(strings.TrimSpace(a), 10, 64)
		y, err2 := strconv.ParseInt(strings.TrimSpace(b), 10, 64)
		if !ok || err1 != nil || err2 != nil || x <= 0 || y <= 0 {
			return nil, fmt.Errorf("-paare: %q passt nicht zu «ID:ID»", t)
		}
		paare = append(paare, [2]int64{x, y})
	}
	return paare, nil
}
