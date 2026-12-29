// SPDX-License-Identifier: MIT

package db

import (
	"slices"
	"strings"
	"testing"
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
