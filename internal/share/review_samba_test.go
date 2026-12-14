// SPDX-License-Identifier: MIT

//go:build samba

package share

// Review of T-15 and T-43 (B-10), against real companions that scripts/check-samba.sh starts: the veto list of a
// passage holds for every spelling of a name and for every session of a connection.

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// passage makes a folder of the given name in the library that Bob may not read, with a folder Public inside that he
// reads, and a file in it that Anna writes over SMB: Bob passes through the folder on the way to his share Public.
func (f *sambaFixture) passage(name string) {
	f.t.Helper()
	ctx := inMain()
	admin := db.Actor{ID: anna.ID, Admin: true}
	dir, err := f.db.CreateFolder(ctx, anna, name, f.company.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.db.SetInherit(ctx, dir.ID, admin, false); err != nil {
		f.t.Fatal(err)
	}
	if err := f.db.SetGrant(ctx, dir.ID, admin, db.ToTenant, "", db.RoleNone); err != nil {
		f.t.Fatal(err)
	}
	public, err := f.db.CreateFolder(ctx, anna, "Public", dir.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.db.SetGrant(ctx, public.ID, admin, db.ToPerson, bob.ID, db.RoleRead); err != nil {
		f.t.Fatal(err)
	}
	f.sync(tenant.Main)
	f.put(anna, "Company", name+`\dismissal-carl.txt`, "x")
	f.sync(tenant.Main)
	f.sync(tenant.Main)
}

// ntStatus is the first NT status smbclient names, or "no error".
func ntStatus(out string) string {
	for _, w := range strings.Fields(out) {
		if strings.HasPrefix(w, "NT_STATUS_") {
			return w
		}
	}
	return "no error"
}

// altName is the 8.3 name smbd gives a name in the share Company, as Anna, who reads it, sees it.
func (f *sambaFixture) altName(name string) string {
	f.t.Helper()
	out, _ := f.smb(tenant.Main, anna, "", "Company", `allinfo "`+name+`"`, "")
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "altname:"); ok {
			return strings.TrimSpace(v)
		}
	}
	f.t.Fatalf("no 8.3 name of %s: %s", name, lastLines(out))
	return ""
}

// A passage folder is hidden by its name: another spelling of that name (case, a decomposed umlaut, the 8.3 short name)
// must not reach it, or a guess tells again that it exists.
func TestSambaPassageHoldsForEverySpelling(t *testing.T) {
	f := setupSamba(t)
	const name = "Persönliches"
	f.passage(name)
	alt := f.altName(name)
	spellings := map[string]string{
		"lower case": "persönliches",
		"upper case": "PERSÖNLICHES",
		"mixed case": "pErSöNlIcHeS",
		"decomposed": "Persönliches",
		"8.3 name":   alt,
		"8.3 lower":  strings.ToLower(alt),
		"exact":      name,
	}
	missing := ntStatus(func() string {
		out, _ := f.smb(tenant.Main, bob, "", "Company", `get Nowhere\dismissal-carl.txt /dev/null`, "")
		return out
	}())
	// Anna reads the folder: these spellings reach it for her, so for Bob they are real ways to it, not names that miss.
	reach := map[string]bool{"lower case": true, "upper case": true, "mixed case": true, "8.3 name": true, "8.3 lower": true, "exact": true}
	for what, s := range spellings {
		out, _ := f.smb(tenant.Main, anna, "", "Company", `get "`+s+`\dismissal-carl.txt" /dev/null`, "")
		if reach[what] && ntStatus(out) != "no error" {
			t.Errorf("%s (%s) does not reach the folder even for Anna, so it proves nothing for Bob: %s", what, s, lastLines(out))
		}
		t.Logf("%s (%s) for Anna: %s", what, s, ntStatus(out))
	}
	for what, s := range spellings {
		exists, _ := f.smb(tenant.Main, bob, "", "Company", `get "`+s+`\dismissal-carl.txt" /dev/null`, "")
		other, _ := f.smb(tenant.Main, bob, "", "Company", `get "`+s+`\dismissal-dave.txt" /dev/null`, "")
		if ntStatus(exists) == "no error" {
			t.Errorf("%s (%s): Bob reads a file in the passage: %s", what, s, lastLines(exists))
		}
		if ntStatus(exists) != ntStatus(other) || ntStatus(exists) != missing {
			t.Errorf("%s (%s): a guessed name shows that it exists: %s and %s against %s for a missing folder",
				what, s, ntStatus(exists), ntStatus(other), missing)
		}
		list, _ := f.smb(tenant.Main, bob, "", "Company", `ls "`+s+`\*"`, "")
		if ntStatus(list) == "no error" || strings.Contains(list, "Public") || strings.Contains(list, "dismissal") {
			t.Errorf("%s (%s): Bob lists the passage: %s", what, s, lastLines(list))
		}
	}
	if out, _ := f.smb(tenant.Main, bob, "", "Public", "ls", ""); ntStatus(out) != "no error" {
		t.Errorf("Bob does not reach his share Public: %s", lastLines(out))
	}
}

// sessions is a client of impacket inside the companion that signs in twice on one connection, as a terminal server
// does for its users: first as the user of the session it then works in, then as a second user, and only after that
// connects to the share as the first one and opens each path. It prints a line per path: the path and OK or the status.
const sessions = `
import copy, sys
from impacket.smbconnection import SMBConnection, SessionError
share, first, first_pw, second, second_pw = sys.argv[1:6]
c = SMBConnection("localhost", "127.0.0.1")
s = c._SMBConnection
fresh = copy.deepcopy(s._Session)
c.login(first, first_pw)
mine = s._Session
s._Session = copy.deepcopy(fresh)
c.login(second, second_pw)
s._Session = mine
tid = c.connectTree(share)
for p in sys.argv[6:]:
    try:
        c.closeFile(tid, c.openFile(tid, p))
        print(p, "OK")
    except SessionError as e:
        print(p, e.getErrorString()[0])
`

// openInSessions runs the client above as first (with second signed in after it on the same connection) and returns
// the answer per path.
func (f *sambaFixture) openInSessions(first, second account.User, share string, paths ...string) map[string]string {
	f.t.Helper()
	python := sambaEnv(f.t, "UNDERDOC_TEST_SAMBA_PYTHON")[tenant.Main]
	args := append([]string{"-", share, first.Login, f.password[tenant.Main+"/"+first.ID], second.Login, f.password[tenant.Main+"/"+second.ID]}, paths...)
	cmd := exec.Command(python, args...) // #nosec G204 -- a test
	cmd.Stdin = strings.NewReader(sessions)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("the client of two sessions: %v %s", err, lastLines(string(out)))
	}
	answers := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if i := strings.LastIndex(line, " "); i > 0 {
			answers[line[:i]] = line[i+1:]
		}
	}
	return answers
}

// The veto list of a passage belongs to the user of a session, not to the connection: where several sessions share one
// connection (a terminal server), the one signed in last must not decide what another sees. Bob passes through HR, Anna
// reads it; each signs in on a connection where the other signed in after them.
func TestSambaPassageHoldsForEverySessionOfAConnection(t *testing.T) {
	f := setupSamba(t)
	f.passage("HR")
	bobs := f.openInSessions(bob, anna, "Company", `HR\dismissal-carl.txt`, `HR\dismissal-dave.txt`, `Nowhere\dismissal-carl.txt`)
	if bobs[`HR\dismissal-carl.txt`] == "OK" {
		t.Errorf("Bob reads a file in the passage: %v", bobs)
	}
	if bobs[`HR\dismissal-carl.txt`] != bobs[`HR\dismissal-dave.txt`] || bobs[`HR\dismissal-carl.txt`] != bobs[`Nowhere\dismissal-carl.txt`] {
		t.Errorf("with Anna signed in after him on his connection, a guessed name shows Bob that it exists: %v", bobs)
	}
	annas := f.openInSessions(anna, bob, "Company", `HR\dismissal-carl.txt`)
	if annas[`HR\dismissal-carl.txt`] != "OK" {
		t.Errorf("with Bob signed in after her on her connection, Anna loses HR: %v", annas)
	}
}

// With a domain the list per user holds as well (B-10): the account of the gate number passes through HR on the way to
// a share of its own and cannot tell a name there that exists from one that does not, while Dora, who reads HR, keeps
// it. smbd names the user by the SID of the UID, which a domain account's token holds as a local account's does.
func TestSambaDomainPassageTellsNoGuessedNames(t *testing.T) {
	f := setupDomain(t)
	ctx := inCorp()
	admin := db.Actor{ID: dora.ID, Admin: true}
	hr, err := f.db.CreateFolder(ctx, dora, "HR", f.company.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.SetInherit(ctx, hr.ID, admin, false); err != nil {
		t.Fatal(err)
	}
	if err := f.db.SetGrant(ctx, hr.ID, admin, db.ToTenant, "", db.RoleNone); err != nil {
		t.Fatal(err)
	}
	public, err := f.db.CreateFolder(ctx, dora, "Public", hr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.SetGrant(ctx, public.ID, admin, db.ToPerson, numbr.ID, db.RoleRead); err != nil {
		t.Fatal(err)
	}
	f.sync()
	if out := f.smb(`EXAMPLE\dora`, f.password, "Company", `put /dev/stdin HR\dismissal-carl.txt`); !signedIn(out) {
		t.Fatalf("Dora writes into HR: %s", out)
	}
	f.sync()
	f.sync()
	exists := ntStatus(f.smb(`EXAMPLE\4711`, f.password, "Company", `get HR\dismissal-carl.txt /dev/null`))
	other := ntStatus(f.smb(`EXAMPLE\4711`, f.password, "Company", `get HR\dismissal-dave.txt /dev/null`))
	missing := ntStatus(f.smb(`EXAMPLE\4711`, f.password, "Company", `get Nowhere\dismissal-carl.txt /dev/null`))
	if exists == "no error" || exists != other || exists != missing {
		t.Errorf("a guessed name in HR shows the account of the gate number that it exists: %s and %s against %s", exists, other, missing)
	}
	if out := f.smb(`EXAMPLE\4711`, f.password, "Public", "ls"); !signedIn(out) {
		t.Errorf("the account of the gate number does not reach its share Public: %s", lastLines(out))
	}
	if out := f.smb(`EXAMPLE\dora`, f.password, "Company", `ls HR\*`); !strings.Contains(out, "dismissal-carl") {
		t.Errorf("HR is hidden from Dora too: %s", lastLines(out))
	}
}
