//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
)

// TestTheLogSettings: in the Log of the tab Rights an administrator sets how long each class of the log keeps its
// entries; reads go on only with the confirmation that a works agreement or the information of the people is in place,
// and the change shows in the log as audit (T-44).
func TestTheLogSettings(t *testing.T) {
	// The settings of the log are for administrators: the group ops of Anna's sign-in holds the role.
	b, base := setupAsAdmin(t)
	b.open(base + "/o/plan")
	b.ready("Network plan")
	b.clickOn(`[data-act="view"][data-id="rights"]`, 1)
	b.clickOn(`[data-act="sec"][data-id="log"]`, 1)
	form := `[data-rights="log"] form[data-rform="keep"]`
	if !b.waitFor(`!!document.querySelector('` + form + ` input[name="access"]')`) {
		t.Fatalf("no settings of the log: %s", b.eval(`document.querySelector('[aria-label=Nav3] aside.card')?.innerText`))
	}
	if got := b.eval(`[...document.querySelectorAll('` + form + ` input[type=number]')].map(i => i.name + '=' + i.value).join(' ')`); got != "versions=365 audit=365 access=90 ai=365 feeds=365" {
		t.Errorf("the days of each class: %q", got)
	}
	settings := func() string {
		b.eval(`window.ls = null; fetch('/api/log/settings').then(r => r.json()).then(j => { window.ls = j.accessOn + ' ' + j.classes.map(c => c.days).join(' '); }); ''`)
		if !b.waitFor(`window.ls !== null`) {
			t.Fatal("no settings")
		}
		return b.eval(`window.ls`)
	}
	// Reads on without the confirmation: refused, nothing changes.
	b.eval(`(() => { const f = document.querySelector('` + form + `'); f.elements.accessOn.checked = true; f.elements.access.value = '30'; f.requestSubmit(); })()`)
	if !b.waitFor(`(document.querySelector('[aria-label=Nav3] aside.card')?.innerText || '').includes('works agreement')`) {
		t.Errorf("the refusal says why: %s", b.eval(`document.querySelector('[aria-label=Nav3] aside.card')?.innerText`))
	}
	if got := settings(); got != "false 365 365 90 365 365" {
		t.Errorf("refused, nothing changed: %q", got)
	}
	b.eval(`(() => { const f = document.querySelector('` + form + `'); f.elements.accessOn.checked = true; f.elements.confirm.checked = true; f.elements.access.value = '30'; f.requestSubmit(); })()`)
	if !b.waitFor(`(document.querySelector('` + form + `')?.innerText || '').includes('Reads confirmed by')`) {
		t.Errorf("confirmed: %s", b.eval(`document.querySelector('[aria-label=Nav3] aside.card')?.innerText`))
	}
	if got := settings(); got != "true 365 365 30 365 365" {
		t.Errorf("reads on, kept 30 days: %q", got)
	}
	if !b.waitFor(`!!document.querySelector('[data-rights="log"] ol.timeline[data-log] > li[data-entry="log kept"][data-class="audit"]')`) {
		t.Errorf("the change is in the log as audit: %s", b.eval(`document.querySelector('[data-rights="log"]')?.innerText`))
	}
	if text := b.eval(`document.querySelector('[data-rights="log"] li[data-entry="log kept"]')?.innerText || ''`); !strings.Contains(text, "reads on") {
		t.Errorf("the entry says what changed: %q", text)
	}
	b.shot("log-settings")
}
