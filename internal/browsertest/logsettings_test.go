//go:build browser

// SPDX-License-Identifier: MIT

package browsertest

import (
	"strings"
	"testing"
)

// TestTheLogSettings: in the Log of the tab Rights an administrator sets how long each class of the log keeps its
// entries; reads go on only in one of four cases (T-136: Germany or Austria, with or without a works council), each
// naming what is confirmed for it, and the change shows in the log as audit (T-44).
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
	// The case names what is confirmed for it (T-136); before one is chosen nothing can be confirmed.
	if got := b.eval(`(() => { const f = document.querySelector('` + form + `'); return f.elements.confirm.disabled + ' ' + f.querySelector('[data-confirm-text]').textContent; })()`); got != "true Choose the case first." {
		t.Errorf("no case chosen: %q", got)
	}
	for c, want := range map[string]string{
		"de-council": "A works agreement on logging reads is in place, or a ruling of the conciliation board",
		"de-none":    "The people were informed before reads are logged",
		"at-council": "§ 96 (1) 3 ArbVG where human dignity is touched",
		"at-none":    "Each person consented in writing where human dignity is touched (§ 10 AVRAG)",
	} {
		got := b.eval(`(() => { const f = document.querySelector('` + form + `'); f.elements.case.value = '` + c + `'; f.elements.case.dispatchEvent(new Event('change', {bubbles: true})); return f.elements.confirm.disabled + ' ' + f.querySelector('[data-confirm-text]').textContent; })()`)
		if !strings.HasPrefix(got, "false ") || !strings.Contains(got, want) {
			t.Errorf("the case %s says %q", c, got)
		}
	}
	// No case again: nothing can be confirmed.
	if got := b.eval(`(() => { const f = document.querySelector('` + form + `'); f.elements.case.value = ''; f.elements.case.dispatchEvent(new Event('change', {bubbles: true})); return f.elements.confirm.disabled + ' ' + f.querySelector('[data-confirm-text]').textContent; })()`); got != "true Choose the case first." {
		t.Errorf("the case taken back: %q", got)
	}
	if !strings.Contains(b.eval(`document.querySelector('`+form+` [data-confirm-hint]')?.innerText || ''`), "never replaces co-determination") {
		t.Error("the form does not say that information never replaces co-determination")
	}
	b.eval(`(() => { const f = document.querySelector('` + form + `'); f.elements.case.value = 'at-none'; f.elements.case.dispatchEvent(new Event('change', {bubbles: true})); f.elements.accessOn.checked = true; f.elements.confirm.checked = true; f.elements.access.value = '30'; f.requestSubmit(); })()`)
	if !b.waitFor(`(document.querySelector('` + form + `')?.innerText || '').includes('Reads confirmed by')`) {
		t.Errorf("confirmed: %s", b.eval(`document.querySelector('[aria-label=Nav3] aside.card')?.innerText`))
	}
	if text := b.eval(`document.querySelector('` + form + `')?.innerText || ''`); !strings.Contains(text, "Austria, without a works council") {
		t.Errorf("the confirmation names the case: %q", text)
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
