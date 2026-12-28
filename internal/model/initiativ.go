package model

import "time"

// Initiativ ist eine Firma, bei der eine Initiativbewerbung möglich ist. Keine Stelle, kein Match.
type Initiativ struct {
	ID             int64     `json:"id"`
	Firma          string    `json:"firma"`
	Ort            string    `json:"ort"`
	URL            string    `json:"url"`
	Kontakt        string    `json:"kontakt"`
	ZuletztGesehen time.Time `json:"zuletzt_gesehen"`
}
