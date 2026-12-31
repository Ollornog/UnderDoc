// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// NewAccount is an account an import makes in its own transaction (T-189): bound to the lasting ID of a person of the
// gate before their first sign-in, as `underdoc account add` makes one, without an administrator's mark and without
// groups of the gate. The login and the name stand in until that first sign-in, which brings those of the gate.
type NewAccount struct {
	RemoteID, Login, Name string
}

// newAccountMark begins the stand-in for the ID of an account an import makes (NewAccountRef).
const newAccountMark = "\x00new account "

// NewAccountRef stands for the ID of the account an import makes for a lasting ID, in ImportSet.Locked and in the admins
// and members of ImportSet.Groups, until the import has made it.
func NewAccountRef(remoteID string) string { return newAccountMark + remoteID }

// checkNewAccount checks a lasting ID, a login, a name and a mail address as an account takes them.
func checkNewAccount(remoteID, login, name, email string) (string, string, string, error) {
	if !remoteIDPattern.MatchString(remoteID) {
		return "", "", "", ErrRemoteID
	}
	login, name, email = strings.TrimSpace(login), strings.TrimSpace(name), strings.TrimSpace(email)
	if name == "" {
		name = login
	}
	for _, s := range []string{login, name} {
		if n := utf8.RuneCountInString(s); n < 1 || n > 200 || strings.ContainsFunc(s, unicode.IsControl) {
			return "", "", "", ErrLogin
		}
	}
	if utf8.RuneCountInString(email) > 320 || strings.ContainsFunc(email, unicode.IsControl) {
		return "", "", "", ErrLogin
	}
	return login, name, email, nil
}

// makeAccounts makes the accounts of an import in its transaction, before its groups and collections, and puts their IDs
// in place of the stand-ins of set. A lasting ID that has an account by now keeps it, as `underdoc account add` keeps
// it. It returns the logins of the accounts it made.
func makeAccounts(ctx context.Context, tx pgx.Tx, set *ImportSet) ([]string, error) {
	if len(set.NewAccounts) == 0 {
		return nil, nil
	}
	ids := map[string]string{}
	var made []string
	for _, n := range set.NewAccounts {
		login, name, _, err := checkNewAccount(n.RemoteID, n.Login, n.Name, "")
		if err != nil {
			return nil, fmt.Errorf("the account for %s: %w", n.RemoteID, err)
		}
		if _, twice := ids[NewAccountRef(n.RemoteID)]; twice {
			return nil, fmt.Errorf("the account for %s is named twice", n.RemoteID)
		}
		var accountID string
		err = tx.QueryRow(ctx, "SELECT id FROM accounts WHERE remote_id = $1", n.RemoteID).Scan(&accountID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			// The import names the account by its login (owners, entries): one that another account has would name
			// neither of them.
			var taken bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM accounts WHERE login = $1)", login).Scan(&taken); err != nil {
				return nil, err
			}
			if taken || slices.Contains(made, login) {
				return nil, fmt.Errorf("the account for %s: another account has the login %q here", n.RemoteID, login)
			}
			// Made as the first request of the person would make it, but as nobody's session: no groups of the gate, no
			// mark of an administrator, and it begins to read with what the import gives it.
			if accountID, err = newGateAccount(ctx, tx, account.User{RemoteID: n.RemoteID, Login: login, Name: name, Kind: account.KindPerson}); err != nil {
				return nil, err
			}
			if err := signInReads(ctx, tx, accountID, true, nil, nil, false, false, func() error { return nil }); err != nil {
				return nil, err
			}
			made = append(made, login)
		case err != nil:
			return nil, err
		}
		ids[NewAccountRef(n.RemoteID)] = accountID
	}
	swap := func(list []string) ([]string, error) {
		out := slices.Clone(list)
		for i, v := range out {
			if !strings.HasPrefix(v, newAccountMark) {
				continue
			}
			id, ok := ids[v]
			if !ok {
				return nil, fmt.Errorf("an account the import names is not among those it makes: %s", strings.TrimPrefix(v, newAccountMark))
			}
			out[i] = id
		}
		return out, nil
	}
	var err error
	if set.Locked, err = swap(set.Locked); err != nil {
		return nil, err
	}
	groups := slices.Clone(set.Groups)
	for i := range groups {
		if groups[i].Admins, err = swap(groups[i].Admins); err != nil {
			return nil, err
		}
		if groups[i].Members, err = swap(groups[i].Members); err != nil {
			return nil, err
		}
	}
	set.Groups = groups
	addresses := slices.Clone(set.Addresses)
	for i := range addresses {
		if addresses[i].Person == "" {
			continue
		}
		person, err := swap([]string{addresses[i].Person})
		if err != nil {
			return nil, err
		}
		addresses[i].Person = person[0]
	}
	set.Addresses = addresses
	return made, nil
}
