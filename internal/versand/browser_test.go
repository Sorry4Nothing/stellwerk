package versand

import (
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// Gibt der Aufrufer vor dem Dienst auf, endet ein Absenden als «unklar».
func TestBrowserLimitLaengerAlsDerDienst(t *testing.T) {
	b, err := os.ReadFile("../../browser/dienst.py")
	if err != nil {
		t.Fatal(err)
	}
	dienst := 100 * time.Second // letztes Bild und Aufräumen, siehe aufraeumen in formular.py
	for _, name := range []string{"WARTEN", "ZEITLIMIT"} {
		m := regexp.MustCompile(`(?m)^` + name + ` = (\d+)`).FindSubmatch(b)
		if m == nil {
			t.Fatal(name, "fehlt in dienst.py")
		}
		s, _ := strconv.Atoi(string(m[1]))
		dienst += time.Duration(s) * time.Second
	}
	if browserLimit < dienst {
		t.Errorf("browserLimit %v, der Dienst braucht bis %v", browserLimit, dienst)
	}
}
