package profil

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Dateitypen, die wir annehmen.
const (
	TypDocx = "docx"
	TypPDF  = "pdf"
	TypMD   = "md"
	TypTxt  = "txt"
)

// MaxDatei ist die grösste erlaubte Lebenslauf-Datei.
const MaxDatei = 2 << 20

const (
	maxXML    = 8 << 20 // entpackt höchstens so viel aus einem Word-Dokument (Schutz vor Zip-Bomben)
	maxText   = 200_000 // Zeichen Textauszug
	zeitlimit = 30 * time.Second
)

// ErrTyp: Typ oder Inhalt der Datei ist nicht erlaubt. ErrLesen: die Datei ist erlaubt, aber nicht lesbar.
var (
	ErrTyp   = errors.New("dateityp nicht erlaubt")
	ErrLesen = errors.New("datei nicht lesbar")
)

// Erkennen bestimmt den Typ am Inhalt (Magic Bytes) und prüft, dass er zur
// Endung passt. Die Endung stammt aus dem Namen der Datei, den wir sonst nie
// verwenden; sie dient nur als Hinweis für Text (.md oder .txt).
func Erkennen(daten []byte, endung string) (string, error) {
	endung = strings.TrimPrefix(strings.ToLower(endung), ".")
	switch {
	case len(daten) == 0:
		return "", fmt.Errorf("%w: die Datei ist leer", ErrLesen)
	case bytes.HasPrefix(daten, []byte("%PDF-")):
		if endung != TypPDF {
			return "", ErrTyp
		}
		return TypPDF, nil
	case bytes.HasPrefix(daten, []byte("PK\x03\x04")):
		// Ein Zip ist nur ein Word-Dokument, wenn word/document.xml drin steht.
		if endung != TypDocx {
			return "", ErrTyp
		}
		z, err := zip.NewReader(bytes.NewReader(daten), int64(len(daten)))
		if err != nil || zipEintrag(z, "word/document.xml") == nil {
			return "", ErrTyp
		}
		return TypDocx, nil
	case endung == TypMD || endung == TypTxt:
		// Text: gültiges UTF-8, keine Nullbytes (sonst ist es etwas Binäres).
		if !utf8.Valid(daten) || bytes.IndexByte(daten, 0) >= 0 {
			return "", ErrTyp
		}
		return endung, nil
	}
	return "", ErrTyp
}

func zipEintrag(z *zip.Reader, name string) *zip.File {
	for _, f := range z.File {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// Leser macht aus einer Datei Text. Word und Text lesen wir in Go; PDF liest
// das Skript dossier/textauszug.py mit pypdf in einem eigenen Prozess mit Zeitlimit.
type Leser struct {
	Python string
	Skript string
	// Lauf startet einen Prozess und liefert seine Standardausgabe. Im Test ersetzbar.
	Lauf func(ctx context.Context, args ...string) ([]byte, error)
}

// NeuerLeser nimmt python3 (oder STELLWERK_PYTHON) und dossier/textauszug.py.
func NeuerLeser() *Leser {
	py := os.Getenv("STELLWERK_PYTHON")
	if py == "" {
		py = "python3"
	}
	return &Leser{Python: py, Skript: filepath.Join("dossier", "textauszug.py"), Lauf: ausfuehren}
}

// ausfuehren startet ohne Shell (SR-25), mit eigenem Python-Modus (-I), nur Standardausgabe.
func ausfuehren(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	var aus bytes.Buffer
	cmd.Stdout = &limitSchreiber{w: &aus, rest: 4 * maxText}
	err := cmd.Run() // erst laufen lassen, dann lesen
	return aus.Bytes(), err
}

// limitSchreiber nimmt höchstens rest Bytes an und verwirft den Rest.
type limitSchreiber struct {
	w    *bytes.Buffer
	rest int
}

func (l *limitSchreiber) Write(p []byte) (int, error) {
	if len(p) > l.rest {
		l.w.Write(p[:l.rest])
		l.rest = 0
	} else {
		l.w.Write(p)
		l.rest -= len(p)
	}
	return len(p), nil
}

// Text liefert den Textauszug einer Datei, die Erkennen schon als typ bestätigt hat.
// pfad wird nur für PDF gebraucht; daten ist der Inhalt.
func (l *Leser) Text(ctx context.Context, typ string, daten []byte, pfad string) (string, error) {
	ctx, abbruch := context.WithTimeout(ctx, zeitlimit)
	defer abbruch()
	var t string
	switch typ {
	case TypMD, TypTxt:
		t = string(daten)
	case TypDocx:
		var err error
		if t, err = docxText(daten); err != nil {
			return "", err
		}
	case TypPDF:
		aus, err := l.Lauf(ctx, l.Python, "-I", l.Skript, pfad)
		if err != nil {
			return "", ErrLesen
		}
		t = string(aus)
	default:
		return "", ErrTyp
	}
	t = strings.ToValidUTF8(strings.ReplaceAll(t, "\x00", ""), "")
	if r := []rune(t); len(r) > maxText {
		t = string(r[:maxText])
	}
	if strings.TrimSpace(t) == "" {
		return "", fmt.Errorf("%w: kein Text gefunden", ErrLesen)
	}
	return t, nil
}

// docxText holt den Text aus word/document.xml: ein Absatz je Zeile, Tabs und
// Zeilenumbrüche bleiben. Mehr braucht die Erkennung nicht.
func docxText(daten []byte) (string, error) {
	z, err := zip.NewReader(bytes.NewReader(daten), int64(len(daten)))
	if err != nil {
		return "", ErrLesen
	}
	f := zipEintrag(z, "word/document.xml")
	if f == nil {
		return "", ErrLesen
	}
	rc, err := f.Open()
	if err != nil {
		return "", ErrLesen
	}
	defer rc.Close()
	// Mehr als maxXML Bytes entpackt heisst: Zip-Bombe oder riesiges Dokument. Beides lehnen wir ab.
	lim := &io.LimitedReader{R: rc, N: maxXML + 1}
	dec := xml.NewDecoder(lim)
	var sb strings.Builder
	imText := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil || lim.N <= 0 {
			return "", ErrLesen
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				imText = true
			case "tab":
				sb.WriteByte('\t')
			case "br", "cr":
				sb.WriteByte('\n')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				imText = false
			case "p":
				sb.WriteByte('\n')
			}
		case xml.CharData:
			if imText {
				sb.Write(t)
			}
		}
	}
	return sb.String(), nil
}
