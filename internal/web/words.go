// SPDX-License-Identifier: MIT

package web

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Ollornog/UnderDoc/internal/connector"
	"github.com/Ollornog/UnderDoc/internal/netplan"
)

// sourceReasons are the sentences the connectors give for a source that fails (connector: reason and remote). What a
// remote system says itself is not among them and stays as it is.
var sourceReasons = []string{
	"cancelled",
	"the source is not set up right; an administrator can check its settings",
	"the source failed",
	"the address of the service is not one the operator lets sources reach",
	"the service cannot be reached",
	"the answer of the service broke off",
	"the answer of the service is larger than 4 MiB",
	"the service answered no JSON of the protocol",
	"the service answered another number of values than keys",
}

var serviceStatus = regexp.MustCompile(`^the service answered (\d+)$`)

// fieldsError says in the language of the reader why a source gives no fields; an error it does not know, and every
// error in English, is kept.
func fieldsError(lang, system string, err error) error {
	if err == nil || lang != "de" {
		return err
	}
	message := err.Error()
	if message == system+" gives no fields" {
		return errors.New(translate(lang, "%s gives no fields", system))
	}
	if rest, ok := strings.CutPrefix(message, connector.ErrSource.Error()+": "+system); ok {
		if rest == " has no credential yet" {
			return errors.New(translate(lang, "%s has no credential yet", system))
		}
		return errors.New(system + ": " + translate(lang, "the source is not set up right; an administrator can check its settings"))
	}
	said, ok := strings.CutPrefix(message, system+": ")
	if !ok {
		return err
	}
	if after, ok := strings.CutPrefix(said, "did not answer within "); ok {
		return errors.New(system + ": " + translate(lang, "did not answer within %s", after))
	}
	if m := serviceStatus.FindStringSubmatch(said); m != nil {
		return errors.New(system + ": " + translate(lang, "the service answered %s", m[1]))
	}
	if slices.Contains(sourceReasons, said) {
		return errors.New(system + ": " + translate(lang, said))
	}
	return err
}

// brokenBadge is how the renderer shows a link or a picture that leads nowhere (markdown.writeBroken): the reason as
// its title and in front of the label.
var brokenBadge = regexp.MustCompile(`<span class="badge" data-variant="destructive" title="([^"]*)">([^<]*)</span>`)

// brokenReasons are the reasons the renderer gives, besides a wiki link that fits several pages.
var brokenReasons = []string{"no such page", "no such page or file", "no such image", "link type not allowed", "image type not allowed"}

// brokenIn says in the language of the reader why the links and pictures of rendered Markdown lead nowhere.
func brokenIn(lang, rendered string) string {
	if lang != "de" || !strings.Contains(rendered, `data-variant="destructive" title="`) {
		return rendered
	}
	return brokenBadge.ReplaceAllStringFunc(rendered, func(badge string) string {
		m := brokenBadge.FindStringSubmatch(badge)
		label, ok := strings.CutPrefix(m[2], m[1]+": ")
		if !ok {
			return badge
		}
		var said string
		if fits, ambiguous := strings.CutPrefix(m[1], "ambiguous, fits "); ambiguous {
			said = translate(lang, "ambiguous, fits %s", fits)
		} else if slices.Contains(brokenReasons, m[1]) {
			said = translate(lang, m[1])
		} else {
			return badge
		}
		return `<span class="badge" data-variant="destructive" title="` + said + `">` + said + ": " + label + `</span>`
	})
}

// The words of a network plan have a German table of their own: its columns ("Change", "Target") mean something else
// than the same word on a button. TestTheWordsOfTheTables checks that none is missing (B-36).
var planWords = [][2]string{
	// What the section says.
	{"actual", "Ist"},
	{"target", "Soll"},
	{"Change", "Änderung"},
	{"Diagram of the network plan", "Schaubild des Netzplans"},
	{"Views of the network plan", "Ansichten des Netzplans"},
	{"Overview", "Übersicht"},
	{"The diagram has too many boxes and networks to be drawn; the tables show it all.", "Das Schaubild hat zu viele Geräte und Netze, um gezeichnet zu werden; die Tabellen zeigen alles."},
	{"The %s plan names devices but no device export (device_export).", "Der %s-Plan nennt Geräte, aber keinen Geräteexport (device_export)."},
	{"The device export %q of the %s plan is not to be found beside it, or you may not read it.", "Der Geräteexport %q des %s-Plans ist nicht neben ihm zu finden, oder du darfst ihn nicht lesen."},
	{"The device export %s of the %s plan cannot be read: %s", "Der Geräteexport %s des %s-Plans kann nicht gelesen werden: %s"},
	{"The device export %s holds no device %s.", "Der Geräteexport %s enthält kein Gerät %s."},
	{"The device export %s holds more than one device %s.", "Der Geräteexport %s enthält mehr als ein Gerät %s."},
	{"The file of the %s plan is not to be found, or you may not read it.", "Die Datei des %s-Plans ist nicht zu finden, oder du darfst sie nicht lesen."},
	{"The file %q of the %s plan was not found when this page was imported; choose the file in the fields of the page.", "Die Datei %q des %s-Plans wurde beim Import dieser Seite nicht gefunden; wähle die Datei in den Feldern der Seite."},
	{"The %s plan %s cannot be read: %s", "Der %s-Plan %s kann nicht gelesen werden: %s"},
	{"The target plan holds the changes on %s.", "Der Soll-Plan enthält die Änderungen auf %s."},
	{"The target plan holds changes on %s, which is not the actual plan of this page; it shows as written.", "Der Soll-Plan enthält Änderungen auf %s, das nicht der Ist-Plan dieser Seite ist; er erscheint wie geschrieben."},
	{"Actual and target are the same.", "Ist und Soll sind gleich."},
	{"Target against actual: %d added, %d removed, %d changed.", "Soll gegen Ist: %d neu, %d entfällt, %d geändert."},
	{"+ added", "+ neu"},
	{"− removed", "− entfällt"},
	{"~ changed", "~ geändert"},
	{"new", "neu"},
	{"removed", "entfällt"},
	{"yes", "ja"},
	// The names of the tables.
	{"Sites", "Standorte"},
	{"Networks", "Netze"},
	{"Devices in the networks", "Geräte in den Netzen"},
	{"Boxes", "Geräte"},
	{"Cables", "Kabel"},
	{"VPN tunnels", "VPN-Tunnel"},
	{"WAN uplinks", "WAN-Anschlüsse"},
	{"Port forwardings", "Portweiterleitungen"},
	{"Accesses", "Zugänge"},
	// Their columns.
	{"Site", "Standort"},
	{"Name", "Name"},
	{"Role", "Rolle"},
	{"External", "Extern"},
	{"Internet", "Internet"},
	{"VPN DNS", "VPN-DNS"},
	{"Note", "Notiz"},
	{"Network", "Netz"},
	{"VLAN", "VLAN"},
	{"Address", "Adresse"},
	{"Gateway", "Gateway"},
	{"DNS", "DNS"},
	{"On", "An"},
	{"Customer", "Kunde"},
	{"Second address on", "Zweite Adresse an"},
	{"Device", "Gerät"},
	{"Box", "Gerät"},
	{"Place", "Platz"},
	{"Model", "Modell"},
	{"Ports", "Ports"},
	{"Port forwarding", "Portweiterleitung"},
	{"A", "A"},
	{"B", "B"},
	{"Untagged", "Untagged"},
	{"Devices", "Geräte"},
	{"Tunnel", "Tunnel"},
	{"WAN", "WAN"},
	{"Line", "Leitung"},
	{"DynDNS", "DynDNS"},
	{"Bridge", "Bridge"},
	{"Router", "Router"},
	{"Via", "Über"},
	{"Forwarding", "Weiterleitung"},
	{"Port", "Port"},
	{"Access", "Zugang"},
	{"From", "Von"},
	{"Target", "Ziel"},
	{"Way", "Weg"},
	{"Outside", "Außen"},
	// What is wrong in a plan or an export.
	{"line %d: %s", "Zeile %d: %s"},
	{"the file is larger than %d KiB", "die Datei ist größer als %d KiB"},
	{"the file is larger than %d MiB", "die Datei ist größer als %d MiB"},
	{"it is larger than %d KiB", "sie ist größer als %d KiB"},
	{"it is larger than %d MiB", "sie ist größer als %d MiB"},
	{"the file cannot be opened now", "die Datei lässt sich gerade nicht öffnen"},
	{"site %d has no id", "Standort %d hat keine id"},
	{"the site id %q is there twice", "die Standort-id %q steht zweimal da"},
	{"a %s of %s has no name", "ein Eintrag der Art %s in %s hat keinen Namen"},
	{"the %s %q of %s is there twice", "der Eintrag der Art %s %q in %s steht zweimal da"},
	{"network", "Netz"},
	{"device", "Gerät"},
	{"tunnel", "Tunnel"},
	{"expected one value, not a list or mapping", "ein Wert wird erwartet, keine Liste und keine Zuordnung"},
	{"ports is a number, a list or a name", "ports ist eine Zahl, eine Liste oder ein Name"},
	{"ports is a number from 0 to 10000, a list or a name", "ports ist eine Zahl von 0 bis 10000, eine Liste oder ein Name"},
	{`portforwarding is "keine", one forwarding or a list`, `portforwarding ist "keine", eine Weiterleitung oder eine Liste`},
	{"it is not a JSON object", "es ist kein JSON-Objekt"},
	{"its format is not %q", "das Format ist nicht %q"},
	{"more follows the JSON object", "nach dem JSON-Objekt folgt noch etwas"},
	{`the key "%s" is not part of the form`, `der Schlüssel "%s" gehört nicht zur Form`},
}

var planGerman = func() map[string]string {
	out := map[string]string{}
	for _, w := range planWords {
		out[w[0]] = w[1]
	}
	return out
}()

// planSay says a sentence of a network plan in lang. What the table has no words for, such as the message of the
// decoder of a file, stays as it is.
func planSay(lang string) func(string, ...any) string {
	return func(en string, args ...any) string {
		if words, ok := planGerman[en]; ok && lang == "de" {
			en = words
		}
		if len(args) == 0 {
			return en
		}
		return fmt.Sprintf(en, args...)
	}
}

// planYes are the columns of a plan whose cells say "yes" in the words of UnderDoc, not of the file.
var planYes = map[string]bool{"External": true, "Customer": true, "Bridge": true}

// planError is what an error of a plan says in the language of say.
func planError(say func(string, ...any) string, err error) string {
	var e *netplan.Error
	if errors.As(err, &e) {
		return e.In(say)
	}
	return err.Error()
}

// modelReasons are what a setting of a model is refused for (ai.Model.Validate), with %s where a value stands.
var modelReasons = []string{
	"the address is one with https:// (or http:// inside your network), without user, query or fragment",
	"the address is longer than 500 characters",
	"the model needs a name of at most 200 characters",
	"the timeout is %s to %s seconds",
	"the answer length is %s to %s tokens",
	"uses per person and hour are 1 to %s",
	"uses of the workspace per day are 1 to %s",
	"the operator does not let UnderDoc reach %s (UNDERDOC_SOURCE_TARGETS)",
}

// modelReason says in lang why a setting of a model is refused; a sentence it does not know is kept.
func modelReason(lang, reason string) string {
	for _, en := range modelReasons {
		match := regexp.MustCompile("^" + strings.ReplaceAll(regexp.QuoteMeta(en), "%s", "(.+)") + "$").FindStringSubmatch(reason)
		if match == nil {
			continue
		}
		values := make([]any, len(match)-1)
		for i, v := range match[1:] {
			values[i] = v
		}
		return translate(lang, en, values...)
	}
	return reason
}

var tooLargeForTables = regexp.MustCompile(`^this file is too large to show as tables: more than (\d+) (.+)$`)

// reasonIn says in lang why a file cannot be shown as tables. The reason is kept in English beside the file, so it is
// translated here, by its sentence.
func reasonIn(lang, reason string) string {
	if m := tooLargeForTables.FindStringSubmatch(reason); m != nil {
		return translate(lang, "this file is too large to show as tables: more than %s %s", m[1], translate(lang, m[2]))
	}
	return translate(lang, reason)
}
