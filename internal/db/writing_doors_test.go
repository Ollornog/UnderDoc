// SPDX-License-Identifier: MIT

package db

import (
	"errors"
	"testing"

	"github.com/Ollornog/UnderDoc/internal/pagekind"
)

// countingSeal seals like fakeSeal and counts how often it was asked: a door that refuses before it writes never seals.
func countingSeal(n *int) Seal {
	return func(name string) ([]byte, error) { *n++; return []byte(name + "=x"), nil }
}

// TestTheDoorsOfToolsAndSecretsFollowTheMode (T-187): the doors of web tools and of the secrets of a page refuse by the
// mode of the place themselves, before anything is written, with the words of the mode; the guard of the database
// stays the last resort. A person makes, changes and deletes no tool and no secret where only agents write; an agent
// none where only people write.
func TestTheDoorsOfToolsAndSecretsFollowTheMode(t *testing.T) {
	db := open(t)
	p := newWritingPlaces(t, db)
	person, agent := asPerson(anna), asAgent(anna)

	// Made where both write, before its folder turns to agents only.
	workshop := must(db.CreateFolder(person, anna, "Workshop", p.team.ID))
	vault := must(db.CreatePageOf(person, anna, "Vault", workshop.ID, "", pagekind.HowTo))
	tool := must(db.PutTool(person, anna.ID, toolIn(workshop.ID, "rechner", 1)))
	kept := must(db.CreatePageSecret(person, vault.ID, anna.ID, fakeSeal("one")))
	if err := db.SetWriting(person, workshop.ID, Actor{ID: anna.ID}, WritingAgents); err != nil {
		t.Fatal(err)
	}
	// A secret of a page of people only, made by a person.
	human := must(db.CreatePageSecret(person, p.humanPage.ID, anna.ID, fakeSeal("two")))

	// Controls: where both write, the doors are open.
	if _, err := db.PutTool(person, anna.ID, toolIn(p.mixed.ID, "offen", 1)); err != nil {
		t.Errorf("a person makes a tool where both write: %v", err)
	}
	if _, err := db.CreatePageSecret(person, p.mixedPage.ID, anna.ID, fakeSeal("three")); err != nil {
		t.Errorf("a person makes a secret where both write: %v", err)
	}

	// A person where only agents write.
	_, err := db.PutTool(person, anna.ID, toolIn(p.bots.ID, "neu", 1))
	refusedBy(t, "a person makes a tool in agents only", err, ErrAgentsOnly)
	_, err = db.PutTool(person, anna.ID, toolIn(workshop.ID, "rechner", 2))
	refusedBy(t, "a person makes a new version of a tool in agents only", err, ErrAgentsOnly)
	_, err = db.SetToolInfo(person, tool.ID, anna.ID, "Rechner", "")
	refusedBy(t, "a person renames a tool in agents only", err, ErrAgentsOnly)
	refusedBy(t, "a person deletes a tool in agents only", db.DeleteTool(person, tool.ID, anna.ID), ErrAgentsOnly)
	sealed := 0
	_, err = db.CreatePageSecret(person, p.botPage.ID, anna.ID, countingSeal(&sealed))
	refusedBy(t, "a person makes a secret in agents only", err, ErrAgentsOnly)
	refusedBy(t, "a person changes a secret in agents only", db.ChangePageSecret(person, kept, anna.ID, countingSeal(&sealed)), ErrAgentsOnly)
	refusedBy(t, "a person deletes a secret in agents only", db.DeletePageSecret(person, kept, anna.ID), ErrAgentsOnly)
	if sealed != 0 {
		t.Errorf("the door of secrets sealed %d values before it refused", sealed)
	}
	if tools := must(db.Tools(person, workshop.ID, anna.ID)); len(tools) != 1 || tools[0].Version != 1 || tools[0].Title != "rechner" {
		t.Errorf("the tool of agents only is as it was: %+v", tools)
	}

	// An agent where only people write.
	if _, err := db.PutTool(agent, anna.ID, toolIn(p.humans.ID, "agent", 1)); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("an agent makes a tool in people only: %v", err)
	}
	_, err = db.CreatePageSecret(agent, p.humanPage.ID, anna.ID, countingSeal(&sealed))
	refusedBy(t, "an agent makes a secret in people only", err, ErrPeopleOnly)
	// An agent reveals no secret (ADR-7), so to it one that is there is not, whatever the mode.
	if err := db.ChangePageSecret(agent, human, anna.ID, countingSeal(&sealed)); !errors.Is(err, ErrNotFound) {
		t.Errorf("an agent changes a secret in people only: %v", err)
	}
	if err := db.DeletePageSecret(agent, human, anna.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("an agent deletes a secret in people only: %v", err)
	}
	if sealed != 0 {
		t.Errorf("the door of secrets sealed %d values for an agent before it refused", sealed)
	}
	if secrets := must(db.PageSecrets(person, p.humanPage.ID, anna.ID)); len(secrets) != 1 {
		t.Errorf("the secrets of people only are as they were: %+v", secrets)
	}
}
