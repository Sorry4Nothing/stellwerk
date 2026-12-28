package config

import "testing"

func TestVersandLaden(t *testing.T) {
	for _, f := range []struct {
		modus, host, soll string
		fehler            bool
	}{
		{"", "", "aus", false}, {" Test ", "", "test", false}, {"ein", "smtp.muster.example:587", "ein", false},
		{"ja", "", "", true}, {"ein", "ohne-port", "", true},
	} {
		v, err := versandLaden(func(k string) string {
			return map[string]string{"STELLWERK_VERSAND": f.modus, "STELLWERK_SMTP_HOST": f.host}[k]
		}, Mail{User: "u", Passwort: "p"})
		if (err != nil) != f.fehler || err == nil && (v.Modus != f.soll || v.Host == "" || v.User != "u") {
			t.Errorf("%+v: %+v %v", f, v, err)
		}
	}
}
