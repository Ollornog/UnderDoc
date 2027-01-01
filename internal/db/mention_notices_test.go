// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// TestWhatATextMentions (T-217): @login, never in code, in a mail address or in a path; each once.
func TestWhatATextMentions(t *testing.T) {
	for text, want := range map[string][]string{
		"@bob":                                     {"bob"},
		"Ask @Bob, then @bob again.":               {"bob"},
		"(@anna.berg) and @carl's page":            {"anna.berg", "carl"},
		"@anna@example.org":                        {"anna@example.org"},
		`@"Anna Berg" wrote it`:                    {"anna berg"},
		"**@bob**\n\n> @carl":                      {"bob", "carl"},
		"mail anna@bob.example or /@bob or \\@bob": nil,
		"https://social.example/@bob":              nil,
		"`@bob` and ``@carl``":                     nil,
		"```\n@bob\n```":                           nil,
		"    @bob":                                 nil,
		"a line\n```sh\n@bob\n```\n@carl":          {"carl"},
		"@ alone, @. and @@bob":                    nil,
		"":                                         nil,
	} {
		if got := mentionsIn(text); !slices.Equal(got, want) {
			t.Errorf("%q mentions %q, want %q", text, got, want)
		}
	}
	for login, want := range map[string]string{"bob": "@bob", "anna@example.org": "@anna@example.org", "Anna Berg": `@"Anna Berg"`,
		"x.": `@"x."`, "ä.m": "@ä.m"} {
		if got := mentionAs(login); got != want {
			t.Errorf("%q is mentioned as %q, want %q", login, got, want)
		}
	}
}

// TestAMentionInACommentTellsAReader (T-217): who reads is told once, who does not is not told and nothing of them is
// kept; a mention gives no right, and one's own name and a name in code tell nobody.
func TestAMentionInACommentTellsAReader(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	say(t, db, page.ID, anna, 0, "@bob, @bob and @BOB: look. Not `@carl`.\n```\n@carl\n```\n@dora too, and @anna, and @nobody.")
	if got := told(t, db, bob); !same(got, "mention Anna Berg") {
		t.Errorf("bob is told once: %v", got)
	}
	for _, u := range []account.User{carl, dora, anna} {
		if n := stored(t, db, u); n != 0 {
			t.Errorf("nothing is kept for %s: %d", u.Login, n)
		}
	}
	if _, err := db.Object(asPerson(dora), page.ID, dora.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a mention gives dora no right: %v", err)
	}
	readers, others, err := db.Mentioned(asPerson(anna), page.ID, anna.ID, "@bob, @dora, @anna and @nobody")
	if err != nil {
		t.Fatal(err)
	}
	if len(readers) != 1 || readers[0].Login != "bob" || len(others) != 1 || others[0].Login != "dora" {
		t.Errorf("the writer sees who is told and who cannot read: %+v %+v", readers, others)
	}
	in, err := db.InboxOf(asPerson(bob), bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n := in.Notices[0]; n.Page != page.ID || n.PageTitle != "Plan" || n.String() != "Anna Berg mentioned you on Plan" || n.Ref != "" {
		t.Errorf("the notice: %+v %q", n, n.String())
	}
}

// TestAMentionShowsOnlyWhileThePageDoes (T-217): who loses the reading sees no notice, neither title nor count.
func TestAMentionShowsOnlyWhileThePageDoes(t *testing.T) {
	db, ctx := setup(t)
	space, page := teamPage(t, db, ctx)
	say(t, db, page.ID, anna, 0, "@carl have a look.")
	if got := told(t, db, carl); !same(got, "mention Anna Berg") {
		t.Fatalf("carl, while he reads: %v", got)
	}
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, carl.ID, RoleNone); err != nil {
		t.Fatal(err)
	}
	if got := told(t, db, carl); len(got) != 0 {
		t.Errorf("the notice of a page carl lost: %v", got)
	}
	if list, err := db.NoticesOf(asPerson(carl), carl.ID, 10); err != nil || len(list) != 0 {
		t.Errorf("nor in the list: %+v %v", list, err)
	}
}

// TestNoNoticeOfAPageInTheTrash (B-67): a page in the trash, alone or with its collection, shows no notice, neither
// title nor count; restored, the notice is there again.
func TestNoNoticeOfAPageInTheTrash(t *testing.T) {
	db, ctx := setup(t)
	space, page := teamPage(t, db, ctx)
	root := say(t, db, page.ID, bob, 0, "Is the date right?")
	say(t, db, page.ID, anna, root, "Yes.")
	say(t, db, page.ID, anna, 0, "@carl have a look.")
	for _, gone := range []string{page.ID, space.ID} {
		if err := db.Delete(asPerson(anna), gone, anna.ID); err != nil {
			t.Fatal(err)
		}
		for _, who := range []account.User{bob, carl} {
			if got := told(t, db, who); len(got) != 0 {
				t.Errorf("%s, with %s in the trash: %v", who.Login, gone, got)
			}
			if list, err := db.NoticesOf(asPerson(who), who.ID, 10); err != nil || len(list) != 0 {
				t.Errorf("%s, nor in the list: %+v %v", who.Login, list, err)
			}
		}
		if _, err := db.Restore(asPerson(anna), gone, anna.ID); err != nil {
			t.Fatal(err)
		}
		if got := told(t, db, carl); !same(got, "mention Anna Berg") {
			t.Errorf("restored: %v", got)
		}
		if got := told(t, db, bob); !same(got, "reply Anna Berg") {
			t.Errorf("restored: %v", got)
		}
	}
}

// TestAReplyThatMentionsTellsOnce (T-217): the author of a thread who is named in a reply gets the mention alone.
func TestAReplyThatMentionsTellsOnce(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	root := say(t, db, page.ID, bob, 0, "Is the date right?")
	say(t, db, page.ID, anna, root, "Yes, @bob.")
	if got := told(t, db, bob); !same(got, "mention Anna Berg") {
		t.Errorf("one notice: %v", got)
	}
}

// TestAnEditedCommentTellsWhomItNewlyNames (T-217).
func TestAnEditedCommentTellsWhomItNewlyNames(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	c := say(t, db, page.ID, anna, 0, "@bob have a look.")
	edit := func(body string) {
		t.Helper()
		if _, err := db.EditComment(asPerson(anna), c, anna.ID, body); err != nil {
			t.Fatal(err)
		}
	}
	edit("@bob and @carl have a look.")
	if stored(t, db, bob) != 1 || stored(t, db, carl) != 1 {
		t.Errorf("bob is told once, carl when he is named: %d %d", stored(t, db, bob), stored(t, db, carl))
	}
	if err := db.ReadNotice(asPerson(bob), unread(t, db, bob), bob.ID); err != nil {
		t.Fatal(err)
	}
	edit("Nobody.")
	if stored(t, db, bob) != 1 || stored(t, db, carl) != 0 {
		t.Errorf("a name taken out takes the unread notice, not the read one: %d %d", stored(t, db, bob), stored(t, db, carl))
	}
}

// unread is the one unread notice of a person.
func unread(t *testing.T, db *DB, who account.User) int64 {
	t.Helper()
	var id int64
	if err := db.pool.QueryRow(inMain(), "SELECT id FROM notices WHERE account = $1 AND read_at IS NULL", who.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestAMentionInAPageTellsOnceWhileItStands (T-217): the editor saves again and again; a name is told when it is new in
// the page, a half-typed one goes with its notice, and moving text between blocks tells nobody again.
func TestAMentionInAPageTellsOnceWhileItStands(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	car := account.User{ID: "u-car", Login: "car", Name: "Car"}
	if err := db.SeeAccount(ctx, car); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, page.ID, Actor{ID: anna.ID}, ToPerson, car.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	me := asPerson(anna)
	b, err := db.AddBlock(me, page.ID, anna.ID, "", "Ask @car")
	if err != nil {
		t.Fatal(err)
	}
	edit := func(body string) {
		t.Helper()
		if _, err := db.EditBlock(me, page.ID, b.ID, anna.ID, body); err != nil {
			t.Fatal(err)
		}
	}
	edit("Ask @carl about it")
	if stored(t, db, car) != 0 || stored(t, db, carl) != 1 {
		t.Errorf("the half-typed name goes: car %d, carl %d", stored(t, db, car), stored(t, db, carl))
	}
	edit("Ask @carl about it, and @dora.")
	if stored(t, db, carl) != 1 || stored(t, db, dora) != 0 {
		t.Errorf("saved again: carl %d, dora %d", stored(t, db, carl), stored(t, db, dora))
	}
	if err := db.ReadNotice(asPerson(carl), unread(t, db, carl), carl.ID); err != nil {
		t.Fatal(err)
	}
	// A write of the whole page without IDs makes every block anew before the old ones go.
	version, err := db.PageVersion(me, page.ID, anna.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.WriteBlocks(me, page.ID, anna.ID, version, "", []Block{{Body: "Ask @carl about it."}, {Body: "And again @carl."}}, false); err != nil {
		t.Fatal(err)
	}
	if n := stored(t, db, carl); n != 1 {
		t.Errorf("rewriting the page tells nobody again: %d", n)
	}
	// Gone from the page and named anew, later: told again.
	version, _ = db.PageVersion(me, page.ID, anna.ID)
	if _, err := db.WriteBlocks(me, page.ID, anna.ID, version, "", []Block{{Body: "Nothing."}}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(me, page.ID, anna.ID, "", "@carl once more"); err != nil {
		t.Fatal(err)
	}
	if n := stored(t, db, carl); n != 2 {
		t.Errorf("a new mention after the old one went: %d", n)
	}
	// A dry run keeps nothing.
	version, _ = db.PageVersion(me, page.ID, anna.ID)
	if _, err := db.WriteBlocks(me, page.ID, anna.ID, version, "", []Block{{Body: "@bob"}}, true); err != nil {
		t.Fatal(err)
	}
	if n := stored(t, db, bob); n != 0 {
		t.Errorf("a dry run tells nobody: %d", n)
	}
}

// TestADeletedBlockTakesItsUnreadMention (T-217).
func TestADeletedBlockTakesItsUnreadMention(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	b, err := db.AddBlock(asPerson(anna), page.ID, anna.ID, "", "@bob")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteBlock(asPerson(anna), page.ID, b.ID, anna.ID); err != nil {
		t.Fatal(err)
	}
	if n := stored(t, db, bob); n != 0 {
		t.Errorf("the mention went with its block: %d", n)
	}
}

// TestAnImportTellsNobody (T-217): text brought in is written to no one; a page made with its text is.
func TestAnImportTellsNobody(t *testing.T) {
	db, ctx := setup(t)
	space, _ := teamPage(t, db, ctx)
	if _, _, err := db.CreatePageWithSecrets(asPerson(anna), anna, "Imported", space.ID, "", []Block{{Body: "@bob"}}, nil); err != nil {
		t.Fatal(err)
	}
	if n := stored(t, db, bob); n != 0 {
		t.Errorf("an import: %d", n)
	}
	if _, _, err := db.CreatePageWithBlocks(asPerson(anna), anna, "Written", space.ID, "", []Block{{Body: "@bob"}}); err != nil {
		t.Fatal(err)
	}
	if n := stored(t, db, bob); n != 1 {
		t.Errorf("a page written: %d", n)
	}
}

// TestCarriedTextTellsNobody (T-217): a page from a template, a copy and a change taken back bring text that was
// written to no one anew.
func TestCarriedTextTellsNobody(t *testing.T) {
	db, ctx := setup(t)
	space, page := teamPage(t, db, ctx)
	b, err := db.AddBlock(asPerson(anna), page.ID, anna.ID, "", "@bob")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.ReadNotice(asPerson(bob), unread(t, db, bob), bob.ID); err != nil {
		t.Fatal(err)
	}
	once := func(what string) {
		t.Helper()
		if n := stored(t, db, bob); n != 1 {
			t.Errorf("%s: %d notices", what, n)
		}
	}
	if _, err := db.SetTemplate(asPerson(anna), page.ID, anna.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreatePageFrom(asPerson(anna), anna, "From a template", space.ID, page.ID); err != nil {
		t.Fatal(err)
	}
	once("a page from a template")
	if _, err := db.Copy(asPerson(anna), page.ID, anna.ID, space.ID, ""); err != nil {
		t.Fatal(err)
	}
	once("a copy")
	if _, err := db.EditBlock(asAgent(anna), page.ID, b.ID, anna.ID, "Gone."); err != nil {
		t.Fatal(err)
	}
	changes, err := db.AIChanges(asPerson(anna), page.ID, anna.ID)
	if err != nil || len(changes) != 1 {
		t.Fatalf("the agent's change: %+v %v", changes, err)
	}
	if err := db.TakeBack(asPerson(anna), page.ID, b.ID, anna.ID, changes[0].Head, nil); err != nil {
		t.Fatal(err)
	}
	once("a change taken back")
}

// TestAnAgentMentions (T-217): agents may name people; the notice says an agent wrote for its person, who is told too,
// and the one told is judged as a person.
func TestAnAgentMentions(t *testing.T) {
	db, ctx := setup(t)
	_, page := teamPage(t, db, ctx)
	// Bob lets his agents read nothing: that says nothing of what bob himself reads.
	if err := db.SetAgentLimit(asPerson(bob), bob.ID, []string{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddBlock(asAgent(anna), page.ID, anna.ID, "", "@anna and @bob: done."); err != nil {
		t.Fatal(err)
	}
	for _, who := range []account.User{anna, bob} {
		in, err := db.InboxOf(asPerson(who), who.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(in.Notices) != 1 || !in.Notices[0].Agent || in.Notices[0].String() != "an agent for Anna Berg mentioned you on Plan" {
			t.Errorf("%s: %+v", who.Login, in.Notices)
		}
	}
	// A person is never told of their own name, and a person's words are theirs.
	if _, err := db.AddBlock(asPerson(carl), page.ID, carl.ID, "", "@carl"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("carl may only comment: %v", err)
	}
}

// TestAMentionStaysInItsTenant (T-217): the same login in another tenant is another person, who is neither told,
// offered nor named.
func TestAMentionStaysInItsTenant(t *testing.T) {
	db, ctx := setup(t)
	if _, err := db.CreateTenant(ctx, "acme", "Acme"); err != nil {
		t.Fatal(err)
	}
	acme := tenant.With(context.Background(), "acme")
	twin := account.User{ID: "u-twin", Login: "bob", Name: "Bob of Acme"}
	erik := account.User{ID: "u-erik", Login: "erik", Name: "Erik"}
	for _, u := range []account.User{twin, erik} {
		if err := db.SeeAccount(acme, u); err != nil {
			t.Fatal(err)
		}
	}
	_, page := teamPage(t, db, ctx)
	say(t, db, page.ID, anna, 0, "@bob and @erik")
	if got := told(t, db, bob); !same(got, "mention Anna Berg") {
		t.Errorf("the bob of this tenant is told: %v", got)
	}
	var elsewhere int
	if err := db.pool.QueryRow(acme, "SELECT count(*) FROM notices").Scan(&elsewhere); err != nil || elsewhere != 0 {
		t.Errorf("nothing of it is in the other tenant: %d %v", elsewhere, err)
	}
	readers, others, err := db.Mentioned(asPerson(anna), page.ID, anna.ID, "@bob @erik")
	if err != nil || len(readers) != 1 || readers[0].ID != bob.ID || len(others) != 0 {
		t.Errorf("the other tenant's people are nobody here: %+v %+v %v", readers, others, err)
	}
	offered, err := db.Mentionable(asPerson(anna), page.ID, anna.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := logins(offered); !same(got, "bob", "carl") || offered[0].ID != bob.ID {
		t.Errorf("only people of this tenant are offered: %+v", offered)
	}
}

func logins(people []Mention) []string {
	out := []string{}
	for _, p := range people {
		out = append(out, p.Login)
	}
	return out
}

// TestWhomThePickerOffers (T-217): those who may read, without the writer, locked and service accounts and logins two
// share; only to a person in the browser who may comment or write.
func TestWhomThePickerOffers(t *testing.T) {
	db, ctx := setup(t)
	space, page := teamPage(t, db, ctx)
	offered := func(who account.User, query string) []string {
		t.Helper()
		got, err := db.Mentionable(asPerson(who), page.ID, who.ID, query)
		if err != nil {
			t.Fatalf("%s %q: %v", who.Login, query, err)
		}
		return logins(got)
	}
	if got := offered(anna, ""); !same(got, "bob", "carl") {
		t.Errorf("those who read, without anna; not dora: %v", got)
	}
	if got := offered(bob, "an"); !same(got, "anna") {
		t.Errorf("by the start of the login: %v", got)
	}
	if got := offered(anna, "erg"); len(got) != 0 {
		t.Errorf("anna is not offered to herself: %v", got)
	}
	if got := offered(bob, "erg"); !same(got, "anna") {
		t.Errorf("by a part of the name: %v", got)
	}
	if got := offered(anna, "%"); len(got) != 0 {
		t.Errorf("a percent sign is no wildcard: %v", got)
	}
	// Locked, a service account, and a login two accounts share: none of them is offered or told.
	if _, err := db.SetLocked(ctx, carl.ID, true, anna.ID); err != nil {
		t.Fatal(err)
	}
	bot := account.User{ID: "u-bot", Login: "bot", Name: "Bot"}
	twin := account.User{ID: "u-bob2", Login: "Bob", Name: "Another Bob"}
	for _, u := range []account.User{bot, twin} {
		if err := db.SeeAccount(ctx, u); err != nil {
			t.Fatal(err)
		}
		if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, u.ID, RoleRead); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.pool.Exec(ctx, "UPDATE accounts SET service = true WHERE id = $1", bot.ID); err != nil {
		t.Fatal(err)
	}
	if got := offered(anna, ""); len(got) != 0 {
		t.Errorf("locked, service and shared logins: %v", got)
	}
	say(t, db, page.ID, anna, 0, "@carl @bot @bob")
	for _, u := range []account.User{carl, bot, bob, twin} {
		if n := stored(t, db, u); n != 0 {
			t.Errorf("%s is told: %d", u.Name, n)
		}
	}
	// Dora reads nothing, erin only reads: neither asks the picker, and neither does an agent.
	if _, err := db.Mentionable(asPerson(dora), page.ID, dora.ID, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("who does not read: %v", err)
	}
	erin := account.User{ID: "u-erin", Login: "erin", Name: "Erin"}
	if err := db.SeeAccount(ctx, erin); err != nil {
		t.Fatal(err)
	}
	if err := db.SetGrant(ctx, space.ID, Actor{ID: anna.ID}, ToPerson, erin.ID, RoleRead); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Mentionable(asPerson(erin), page.ID, erin.ID, ""); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("who only reads asks for no names: %v", err)
	}
	if _, _, err := db.Mentioned(asPerson(erin), page.ID, erin.ID, "@anna"); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("nor whom a text would mention: %v", err)
	}
	if _, err := db.Mentionable(asAgent(anna), page.ID, anna.ID, ""); !errors.Is(err, ErrAgent) {
		t.Errorf("an agent has no picker: %v", err)
	}
}
