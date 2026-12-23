package store

import (
	"context"
	"testing"

	"github.com/Sorry4Nothing/stellwerk/internal/model"
)

func TestMailMerken(t *testing.T) {
	ctx := context.Background()
	s := neuerStore(t)
	q, err := s.QuelleAnlegen(ctx, "Job-Mails", model.ArtMail, "")
	if err != nil {
		t.Fatal(err)
	}
	bekannt := func(validity, uid uint32, id string) bool {
		b, err := s.MailBekannt(ctx, q.ID, validity, uid, id)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if bekannt(1, 5, "a@example.com") {
		t.Fatal("neue Mail darf nicht bekannt sein")
	}
	for range 2 { // zweimal: darf nicht scheitern
		if err := s.MailMerken(ctx, q.ID, 1, 5, "a@example.com"); err != nil {
			t.Fatal(err)
		}
	}
	if !bekannt(1, 5, "") {
		t.Error("gleiche UID im gleichen Ordnerstand muss bekannt sein")
	}
	if bekannt(2, 5, "") {
		t.Error("andere UIDVALIDITY ohne Message-ID ist eine andere Mail")
	}
	if !bekannt(2, 5, "a@example.com") {
		t.Error("gleiche Message-ID muss bei geänderter UIDVALIDITY bekannt sein")
	}
	if bekannt(2, 6, "b@example.com") {
		t.Error("andere Mail")
	}
	// Leere Message-ID darf nie mit einer anderen leeren zusammenfallen.
	if err := s.MailMerken(ctx, q.ID, 1, 6, ""); err != nil {
		t.Fatal(err)
	}
	if bekannt(3, 7, "") {
		t.Error("leere Message-ID ist kein Treffer")
	}
}
