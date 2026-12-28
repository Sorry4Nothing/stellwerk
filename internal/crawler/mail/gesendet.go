package mail

import (
	"context"
	"errors"
	"slices"

	"github.com/emersion/go-imap/v2"

	"github.com/Sorry4Nothing/stellwerk/internal/config"
)

// Gesendet sagt, ob im Ordner «Gesendet» des Postfachs eine Mail mit dieser Message-ID liegt. Liest nur.
func Gesendet(ctx context.Context, k config.Mail, messageID string) (bool, error) {
	return gesendet(ctx, neu(k, nil, Optionen{}), messageID)
}

func gesendet(ctx context.Context, a *adapter, messageID string) (bool, error) {
	if a.k.User == "" || a.k.Passwort == "" || messageID == "" {
		return false, errors.New("Mail: Zugangsdaten oder Message-ID fehlen")
	}
	ctx, abbrechen := context.WithTimeout(ctx, 2*a.zeit(verbindungsLimit))
	defer abbrechen()
	c, err := a.verbinden(ctx)
	if err != nil {
		return false, err
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	defer c.Close()

	var wunsch *imap.ListOptions
	if caps := c.Caps(); caps.Has(imap.CapSpecialUse) && caps.Has(imap.CapListExtended) { // manche Server nennen das Merkmal nur auf Nachfrage
		wunsch = &imap.ListOptions{ReturnSpecialUse: true}
	}
	liste, err := c.List("", "*", wunsch).Collect()
	if err != nil {
		return false, a.fehler("Ordner lesen fehlgeschlagen", err)
	}
	// Der Name hängt von der Sprache des Postfachs ab, das Merkmal \Sent nicht.
	i := slices.IndexFunc(liste, func(l *imap.ListData) bool { return slices.Contains(l.Attrs, imap.MailboxAttrSent) })
	if i < 0 {
		return false, errors.New("Mail: kein Ordner «Gesendet» gefunden")
	}
	if _, err := c.Select(liste[i].Mailbox, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return false, a.fehler("Ordner «Gesendet» öffnen fehlgeschlagen", err)
	}
	d, err := c.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: messageID}}}, nil).Wait()
	if err != nil {
		return false, a.fehler("Suche fehlgeschlagen", err)
	}
	c.Logout().Wait()
	return len(d.AllUIDs()) > 0, nil
}
