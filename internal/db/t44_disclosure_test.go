// SPDX-License-Identifier: MIT

package db

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
)

// A self-disclosure holds what a person did, also through their agents, and what others did to them in the known
// forms, without who did it, who else is named or why the log of the person was read (T-44, GDPR Art. 15). A title
// shows only of what the person may read now; an entry of another in no known form, or naming an account whose ID
// begins with the person's, is not theirs.
func TestTheSelfDisclosure(t *testing.T) {
	db, ctx := setup(t)
	mine, err := db.CreateCollection(ctx, bob, "Bob's space", "")
	if err != nil {
		t.Fatal(err)
	}
	annas, err := db.CreateCollection(ctx, anna, "Anna's plans", "")
	if err != nil {
		t.Fatal(err)
	}
	write := func(actor, action, object, detail string) {
		t.Helper()
		if err := db.Log(ctx, actor, action, object, detail); err != nil {
			t.Fatal(err)
		}
	}
	write(bob.ID, LogGrant, mine.ID, "tenant read")
	if err := db.LogAgent(ctx, bob.ID, LogChange, mine.ID, "through his agent"); err != nil {
		t.Fatal(err)
	}
	write(anna.ID, LogMember, "", bob.ID+" into g-sales")
	write(anna.ID, LogMember, "", bob.ID+" taken out of 2 of the groups of "+anna.ID+" instead of a lock; on behalf of 1007")
	write(anna.ID, LogAdmin, "", bob.ID+" made an administrator")
	write(anna.ID, LogLocked, "", bob.ID+" locked (gate 1002: locked); on behalf of 1007")
	write(anna.ID, LogGrant, annas.ID, "person "+bob.ID+" read")
	write(anna.ID, LogOwner, mine.ID, "to "+bob.ID)
	write(carl.ID, LogRead, "", "actor "+bob.ID+": a complaint of carl")
	// Not bob's: another account whose ID begins with his, a form not known, an action not known, carl's own.
	write(anna.ID, LogMember, "", bob.ID+"by into g-sales")
	write(anna.ID, LogMember, "", bob.ID+" something else")
	write(anna.ID, LogGroup, "", bob.ID+" into g-sales")
	write(carl.ID, LogRead, "", "actor "+bob.ID+"by")
	write(carl.ID, LogGrant, "", "nothing of bob")

	got, err := db.Disclosure(ctx, bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, e := range got {
		lines = append(lines, e.Actor+"|"+e.Action+"|"+e.ObjectTitle+"|"+e.Detail)
		for _, other := range []string{anna.ID, carl.ID, "1007", "carl", "complaint"} {
			if strings.Contains(e.Actor+e.ActorName+e.Detail, other) {
				t.Errorf("the disclosure names %q: %+v", other, e)
			}
		}
	}
	want := []string{
		bob.ID + "|" + LogGrant + "|Bob's space|tenant read",
		bob.ID + "|" + LogChange + "|Bob's space|through his agent",
		"|" + LogMember + "||you into g-sales",
		"|" + LogMember + "||you taken out of 2 groups instead of a lock",
		"|" + LogAdmin + "||you made an administrator",
		"|" + LogLocked + "||you locked",
		"|" + LogGrant + "||you read",
		"|" + LogOwner + "|Bob's space|to you",
		"|" + LogRead + "||your entries were read",
	}
	// The space is bob's own: the other entries on it come with it, the creating included.
	lines = slices.DeleteFunc(lines, func(l string) bool {
		return strings.HasPrefix(l, bob.ID+"|") && !strings.HasPrefix(l, bob.ID+"|"+LogGrant) && !strings.HasPrefix(l, bob.ID+"|"+LogChange)
	})
	if !slices.Equal(lines, want) {
		t.Errorf("the disclosure of bob:\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if i := slices.IndexFunc(got, func(e Entry) bool { return e.Action == LogChange }); i < 0 || !got[i].Agent {
		t.Errorf("the change through his agent says so: %+v", got)
	}
}

// In the person's own entries too, the self-disclosure masks the identifiers of others, the reason typed for a reading
// and what an entry says of an object the person may not read now; the time, the action and the object always go out
// (review of T-44). What is the person's own, and a count, stays.
func TestTheSelfDisclosureMasksOthersInOwnEntries(t *testing.T) {
	db, ctx := setup(t)
	// Dora is called Anna, Erin bob: a shorter name inside a longer one, and the login of bob as another's name.
	for _, u := range []account.User{carl, {ID: "u-dora", Login: "dora", Name: "Anna"}, {ID: "u-erin", Login: "erin", Name: "bob"}} {
		if err := db.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	for id, remote := range map[string]string{bob.ID: "1002", carl.ID: "1003", anna.ID: "3"} {
		if _, err := db.pool.Exec(ctx, "UPDATE accounts SET remote_id = $2 WHERE id = $1", id, remote); err != nil {
			t.Fatal(err)
		}
	}
	annas, err := db.CreateCollection(ctx, anna, "Anna's plans", "")
	if err != nil {
		t.Fatal(err)
	}
	mine, err := db.CreateCollection(ctx, bob, "Bob's space", "")
	if err != nil {
		t.Fatal(err)
	}
	write := func(action, object, detail string) {
		t.Helper()
		if err := db.Log(ctx, bob.ID, action, object, detail); err != nil {
			t.Fatal(err)
		}
	}
	write(LogMember, "", carl.ID+" into g-sales")
	write(LogLocked, "", carl.ID+" locked (gate 1003: locked); on behalf of 1002")
	write(LogRead, "", "actor "+carl.ID+", before 12: carl may have taken the plans")
	write(LogSecretReaders, mine.ID, "secret s1: only person:"+carl.ID+", group:g-sales")
	write("app password removed", "", "Samba user carl of "+carl.ID)
	write(LogInvited, "", "a note for Anna Berg, anna, carl/dora and bob")
	write(LogPurge, "", "emptied the trash: 3 deleted for good")
	write("samba", annas.ID, "Plans/Salaries.ods over Samba was not taken: locked")
	write(LogChange, "gone000001", "made over Samba")
	write(LogGrant, mine.ID, "tenant read")

	got, err := db.Disclosure(ctx, bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, e := range got {
		if e.Actor != bob.ID || e.Action == LogChange && e.Object == mine.ID {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s|%s|%s|%s|%v", e.Action, e.Object, e.ObjectTitle, e.Detail, e.Masked))
		if e.At.IsZero() {
			t.Errorf("an entry without its time: %+v", e)
		}
	}
	want := []string{
		LogMember + "|||someone into g-sales|true",
		LogLocked + "|||someone locked (gate someone: locked); on behalf of 1002|true",
		LogRead + "|||actor someone, before 12: " + MaskedReason + "|true",
		LogSecretReaders + "|" + mine.ID + "|Bob's space|secret s1: only person:someone, group:g-sales|true",
		"app password removed|||Samba user someone of someone|true",
		LogInvited + "|||a note for someone, someone, someone/someone and bob|true",
		LogPurge + "|||emptied the trash: 3 deleted for good|false",
		"samba|" + annas.ID + "||" + MaskedObject + "|true",
		LogChange + "|gone000001||" + MaskedObject + "|true",
		LogGrant + "|" + mine.ID + "|Bob's space|tenant read|false",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("the own entries of bob:\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// The mask holds also for those no account has (any more), in any case, and for e-mail addresses (review round 5 of
// T-44): an invited person who never signed in, an account gone since, a name in capitals, the address of an account.
// What is the person's own stays.
func TestTheSelfDisclosureMasksThoseNoAccountHas(t *testing.T) {
	db, ctx := setup(t)
	erin := account.User{ID: "u-erin", Login: "erin", Name: "Erin Rand", Email: "e.rand@example.org"}
	if err := db.SeeAccount(ctx, erin); err != nil {
		t.Fatal(err)
	}
	if _, err := db.pool.Exec(ctx, "UPDATE accounts SET remote_id = '1002', email = 'bob@example.org' WHERE id = $1", bob.ID); err != nil {
		t.Fatal(err)
	}
	// Erin and bob have Samba users; Erin's is named in a note of bob, where no account stands.
	if _, err := db.pool.Exec(ctx, `INSERT INTO samba_accounts (account, name, uid, nt_hash) VALUES ('u-erin', 'smb.erin', 3001, '\x00'), ($1, 'smb.bob', 3002, '\x00')`, bob.ID); err != nil {
		t.Fatal(err)
	}
	// Frank had an account; it is gone, his entries name him still.
	if _, err := db.pool.Exec(ctx, "INSERT INTO accounts (id, remote_id, login, name, groups) VALUES ('u-frank', '5150', 'frank', 'Frank Ode', '{}')"); err != nil {
		t.Fatal(err)
	}
	write := func(action, detail string) {
		t.Helper()
		if err := db.Log(ctx, bob.ID, action, "", detail); err != nil {
			t.Fatal(err)
		}
	}
	write(LogInvited, "grace.hopper@example.org (gate 4711) invited, but not put into group g-x; on behalf of 1002")
	write(LogSigninLink, "new sign-in link for u-grace (gate 4711); on behalf of 1002")
	write(LogInvited, "e.rand@example.org (gate 4712) into group g-x with read; on behalf of 1002")
	write(LogGrant, "renamed g-1 to ERIN RAND support")
	write(LogGrant, "a note to E.Rand@example.org")
	write("app password", "copied the files of SMB.ERIN to the share")
	write("app password", "Samba user smb.bob of "+bob.ID)
	write(LogMember, "u-frank into g-sales")
	write(LogGrant, "person u-frank read")
	write(LogOwner, "to u-frank")
	write(LogAdmin, "5150 made an administrator")
	write(LogRead, "actor u-frank, before 12: "+"why")
	write(LogInvited, "bob@example.org (gate 1002) into group g-x with read; on behalf of 1002")
	write(LogPurge, "reads of own agents count for 24 hours")
	if _, err := db.pool.Exec(ctx, "DELETE FROM accounts WHERE id = 'u-frank'"); err != nil {
		t.Fatal(err)
	}
	got, err := db.Disclosure(ctx, bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, e := range got {
		if e.Actor == bob.ID && e.Object == "" {
			lines = append(lines, e.Detail)
		}
	}
	want := []string{
		"someone (gate someone) invited, but not put into group g-x; on behalf of 1002",
		"new sign-in link for someone (gate someone); on behalf of 1002",
		"someone (gate someone) into group g-x with read; on behalf of 1002",
		"renamed g-1 to someone support",
		"a note to someone",
		"copied the files of someone to the share",
		"Samba user smb.bob of " + bob.ID,
		"someone into g-sales",
		"person someone read",
		"to someone",
		"someone made an administrator",
		"actor someone, before 12: " + MaskedReason,
		"bob@example.org (gate 1002) into group g-x with read; on behalf of 1002",
		"reads of own agents count for 24 hours",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("the own entries of bob:\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// An own name of several words stays whole where only the first word of a place is matched, and a longer name of another
// that begins with it is masked (T-148). Of "person Name (ID)" the ID tells whose it is: of an account that is gone
// neither the surname nor the ID stays (T-181).
func TestTheSelfDisclosureKeepsAnOwnNameOfSeveralWords(t *testing.T) {
	db, ctx := setup(t)
	anna := account.User{ID: "u-anna", Login: "aberg", Name: "Anna Berg"}
	if err := db.SeeAccount(ctx, anna); err != nil {
		t.Fatal(err)
	}
	// Each detail, and what the disclosure says of it.
	cases := [][2]string{
		{"read: allow for person Anna Berg (u-anna) on g-1", "read: allow for person Anna Berg (u-anna) on g-1"},
		{"a right of person anna berg", "a right of person anna berg"},
		{"to Anna Berg, person Anna Berg: kept", "to Anna Berg, person Anna Berg: kept"},
		{"read: allow for person Anna Bergmann (u-gone)", "read: allow for person someone (someone)"},
		{"read: allow for person Anna Berg Stone (u-gone)", "read: allow for person someone (someone)"},
		{"read: deny for person Gone Stone (u-gone) on g-2", "read: deny for person someone (someone) on g-2"},
		{"write: deny for person Gone (Ops) Stone (u-gone) on g-3; on behalf of u-anna", "write: deny for person someone (someone) on g-3; on behalf of u-anna"},
		{"read: allow for person Anna Berg (u-gone) on g-4", "read: allow for person Anna Berg (someone) on g-4"},
		// The person under a name they bore before.
		{"read: allow for person Anna Young (u-anna) on g-5", "read: allow for person Anna Young (u-anna) on g-5"},
		// A name that holds the word of a place is taken whole, once.
		{"read: deny for person Contact person Stone (u-gone) on g-6", "read: deny for person someone (someone) on g-6"},
		// The own ID further on does not make another's ID the person's.
		{"a right of person u-gone; kept for Anna Berg (u-anna)", "a right of person someone; kept for Anna Berg (u-anna)"},
	}
	for _, c := range cases {
		if err := db.Log(ctx, anna.ID, LogGrant, "", c[0]); err != nil {
			t.Fatal(err)
		}
	}
	got, err := db.Disclosure(ctx, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]bool{}
	for _, e := range got {
		said[e.Detail] = true
	}
	for _, c := range cases {
		if !said[c[1]] {
			t.Errorf("of %q the disclosure should say %q: %v", c[0], c[1], said)
		}
	}
}
