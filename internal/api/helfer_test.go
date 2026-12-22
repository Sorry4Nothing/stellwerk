package api

import "os"

func writeFile(pfad, inhalt string) error { return os.WriteFile(pfad, []byte(inhalt), 0o600) }
