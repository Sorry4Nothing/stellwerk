package config

import "testing"

func TestBrowserLaden(t *testing.T) {
	for _, f := range []struct {
		url, token string
		ok         bool
	}{
		{"", "", true}, {"", "kurz", true}, {"http://browser:8090", "1234567890123456", true},
		{"http://browser:8090", "kurz", false}, {"browser:8090", "1234567890123456", false}, {"http://a:b@browser", "1234567890123456", false},
	} {
		_, err := browserLaden(func(k string) string {
			return map[string]string{"STELLWERK_BROWSER_URL": f.url, "BROWSER_TOKEN": f.token}[k]
		})
		if (err == nil) != f.ok {
			t.Errorf("%+v: %v", f, err)
		}
	}
}
