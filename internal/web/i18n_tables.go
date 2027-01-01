// SPDX-License-Identifier: MIT

package web

// The words of what the server computes for a page: data tables, tables of pages with fields, tables of spreadsheets
// that do not show (B-36), as pairs of the English sentence and the German one. They join german.
var germanTables = [][2]string{
	// Data tables: what they cannot read and how many rows they show.
	{"A source of this table is not to be found, or you may not read it.", "Eine Quelle dieser Tabelle ist nicht zu finden, oder du darfst sie nicht lesen."},
	{"The file %q was not found when this page was imported; choose the file in the table's source.", "Die Datei %q wurde beim Import dieser Seite nicht gefunden; wähle die Datei in der Quelle der Tabelle."},
	{"%s is no CSV file or spreadsheet.", "%s ist keine CSV-Datei und keine Tabellendatei."},
	{"%s cannot be read now.", "%s kann gerade nicht gelesen werden."},
	{"%s: cannot be read now", "%s: kann gerade nicht gelesen werden"},
	{"%s is no source you may use, so %s:%s stays empty.", "%s ist keine Quelle, die du nutzen darfst, deshalb bleibt %s:%s leer."},
	{"this source needs your credential first: give it in your profile under Sources", "diese Quelle braucht zuerst deine Zugangsdaten: Hinterlege sie in deinem Profil unter Quellen"},
	{"1 row.", "1 Zeile."},
	{"%d of %d rows; narrow them with the filter.", "%d von %d Zeilen; grenze sie mit dem Filter ein."},
	{"%d rows.", "%d Zeilen."},
	{"A table that joins sources names its columns.", "Eine Tabelle, die Quellen zusammenführt, nennt ihre Spalten."},
	{"%s has no column %q, which the order names.", "%s hat keine Spalte %q, die die Sortierung nennt."},
	{"%s has no column %q, which the filter names.", "%s hat keine Spalte %q, die der Filter nennt."},
	{"%s names no columns for the joined table.", "%s nennt keine Spalten für die zusammengeführte Tabelle."},
	{"%s gives %d columns, the joined table has %d.", "%s liefert %d Spalten, die zusammengeführte Tabelle hat %d."},
	{"%s:%s comes from an outside system, which is not connected yet.", "%s:%s kommt aus einem fremden System, das noch nicht angebunden ist."},
	{"%s has no column %q.", "%s hat keine Spalte %q."},
	{"%s has no column %q for the keys of the outside system.", "%s hat keine Spalte %q für die Schlüssel des fremden Systems."},
	{"the filter cannot be read: conditions such as Status=open & Owner~ann | !Done, values with | or & in double quotes", "der Filter ist nicht lesbar: Bedingungen wie Status=open & Owner~ann | !Done, Werte mit | oder & in doppelten Anführungszeichen"},
	{"the order cannot be read: columns apart by commas, such as status=open, -plus, title; at most 5", "die Sortierung ist nicht lesbar: Spalten durch Kommas getrennt, etwa status=open, -plus, title; höchstens 5"},
	{"a data table names its file: source: underdoc:<file>, with title, filter and columns; to join files, columns and a list of sources", "eine Datentabelle nennt ihre Datei: source: underdoc:<file>, mit title, filter und columns; um Dateien zusammenzuführen, columns und eine Liste sources"},
	{"A list of pages does not show in a shared link.", "Eine Seitenliste erscheint nicht in einem geteilten Link."},
	{"More than %d pages you may read lie there; the table looks at the first %d by title. Name a folder as the source.", "Dort liegen mehr als %d Seiten, die du lesen darfst; die Tabelle sieht sich die ersten %d nach Titel an. Nenne einen Ordner als Quelle."},
	{"The pages", "Die Seiten"},
	// The tables of pages with fields.
	{"Page", "Seite"},
	{"Category", "Kategorie"},
	{"By", "Von"},
	{"Description", "Beschreibung"},
	{"Plus", "Plus"},
	{"Status", "Status"},
	// The pages that name a page by a reference field (T-195).
	{"Pages that name this as %s", "Seiten, die diese als %s nennen"},
	{"Cases with participation", "Vorgänge mit Beteiligung"},
	{"Case pages that name the short name %s or link this page.", "Vorgangsseiten, die das Kürzel %s nennen oder diese Seite verlinken."},
	// Tables of spreadsheets that do not show.
	{"%s is no longer a spreadsheet", "%s ist keine Tabellendatei mehr"},
	{"Sheet %s is no longer in %s", "Blatt %s ist nicht mehr in %s"},
	{"Sheet %s is no longer in %s (version %d of %s)", "Blatt %s ist nicht mehr in %s (Version %d vom %s)"},
	{"Sheet %s is hidden in %s (version %d of %s)", "Blatt %s ist in %s ausgeblendet (Version %d vom %s)"},
	{"Range %s is no longer in %s (version %d of %s)", "Bereich %s ist nicht mehr in %s (Version %d vom %s)"},
	{"Range %s is hidden in %s (version %d of %s)", "Bereich %s ist in %s ausgeblendet (Version %d vom %s)"},
	{"Name %s is no longer in %s (version %d of %s)", "Name %s ist nicht mehr in %s (Version %d vom %s)"},
	{"Name %s is hidden in %s (version %d of %s)", "Name %s ist in %s ausgeblendet (Version %d vom %s)"},
	{"Table %s is no longer in %s (version %d of %s)", "Tabelle %s ist nicht mehr in %s (Version %d vom %s)"},
	{"Table %s is hidden in %s (version %d of %s)", "Tabelle %s ist in %s ausgeblendet (Version %d vom %s)"},
	// Why a file shows no tables (reasonIn).
	{"this file takes too long to read as tables", "diese Datei braucht zu lange, um als Tabellen gelesen zu werden"},
	{"this file cannot be shown as tables: it unpacks to far more than it is", "diese Datei kann nicht als Tabellen gezeigt werden: Sie entpackt sich auf weit mehr, als sie ist"},
	{"this file cannot be read as a table", "diese Datei kann nicht als Tabelle gelesen werden"},
	{"this file is too large to show as tables: more than %s %s", "diese Datei ist zu groß, um als Tabellen gezeigt zu werden: mehr als %s %s"},
	{"parts in the archive", "Teile im Archiv"},
	{"rows", "Zeilen"},
	{"columns", "Spalten"},
	{"cells", "Zellen"},
	{"cells in the range written out", "Zellen im ausgeschriebenen Bereich"},
	{"bytes of text in cells", "Bytes Text in Zellen"},
	{"bytes of text", "Bytes Text"},
	{"sheets", "Blätter"},
	{"merged areas", "verbundene Bereiche"},
	{"hidden rows and columns", "ausgeblendete Zeilen und Spalten"},
	{"defined names", "definierte Namen"},
	{"shared strings", "gemeinsame Zeichenketten"},
	{"number formats", "Zahlenformate"},
	{"cell styles", "Zellformate"},
	{"tables", "Tabellen"},
}

// The reasons a source of fields fails (fieldsError).
var germanSources = [][2]string{
	{"%s gives no fields", "%s liefert keine Felder"},
	{"%s has no credential yet", "%s hat noch keine Zugangsdaten"},
	{"did not answer within %s", "hat nicht innerhalb von %s geantwortet"},
	{"cancelled", "abgebrochen"},
	{"the source is not set up right; an administrator can check its settings", "die Quelle ist nicht richtig eingerichtet; die Administration kann ihre Einstellungen prüfen"},
	{"the source failed", "die Quelle ist gescheitert"},
	{"the address of the service is not one the operator lets sources reach", "die Adresse des Dienstes ist keine, die der Betreiber für Quellen freigibt"},
	{"the service cannot be reached", "der Dienst ist nicht erreichbar"},
	{"the service answered %s", "der Dienst antwortete %s"},
	{"the answer of the service broke off", "die Antwort des Dienstes brach ab"},
	{"the answer of the service is larger than 4 MiB", "die Antwort des Dienstes ist größer als 4 MiB"},
	{"the service answered no JSON of the protocol", "der Dienst antwortete nicht mit JSON des Protokolls"},
	{"the service answered another number of values than keys", "der Dienst antwortete mit einer anderen Zahl von Werten als Schlüsseln"},
}

// Why a link or a picture leads nowhere (brokenIn).
var germanBroken = [][2]string{
	{"no such page", "keine solche Seite"},
	{"no such page or file", "keine solche Seite oder Datei"},
	{"no such image", "kein solches Bild"},
	{"link type not allowed", "Art des Links nicht erlaubt"},
	{"image type not allowed", "Art des Bildes nicht erlaubt"},
	{"ambiguous, fits %s", "mehrdeutig, passt auf %s"},
}

// The page after a confirmation in the gate, and why a setting of the AI model is refused (modelReason).
var germanRefusals = [][2]string{
	{"The confirmation in the gate was rejected. Nothing was deleted.", "Die Bestätigung im Gate wurde abgelehnt. Nichts wurde gelöscht."},
	{"The confirmation in the gate has expired. Nothing was deleted.", "Die Bestätigung im Gate ist abgelaufen. Nichts wurde gelöscht."},
	{"The confirmation in the gate was not given. Nothing was deleted.", "Die Bestätigung im Gate wurde nicht gegeben. Nichts wurde gelöscht."},
	{"the address is one with https:// (or http:// inside your network), without user, query or fragment", "die Adresse ist eine mit https:// (oder http:// in deinem Netz), ohne Benutzer, Abfrage oder Fragment"},
	{"the address is longer than 500 characters", "die Adresse ist länger als 500 Zeichen"},
	{"the model needs a name of at most 200 characters", "das Modell braucht einen Namen mit höchstens 200 Zeichen"},
	{"the timeout is %s to %s seconds", "die Zeitgrenze ist %s bis %s Sekunden"},
	{"the answer length is %s to %s tokens", "die Antwortlänge ist %s bis %s Tokens"},
	{"uses per person and hour are 1 to %s", "Nutzungen je Person und Stunde sind 1 bis %s"},
	{"uses of the workspace per day are 1 to %s", "Nutzungen des Arbeitsbereichs je Tag sind 1 bis %s"},
	{"the operator does not let UnderDoc reach %s (UNDERDOC_SOURCE_TARGETS)", "der Betreiber lässt UnderDoc %s nicht erreichen (UNDERDOC_SOURCE_TARGETS)"},
}

func init() {
	for _, w := range germanRefusals {
		german[w[0]] = w[1]
	}
	for _, w := range germanBroken {
		german[w[0]] = w[1]
	}
	for _, w := range germanSources {
		german[w[0]] = w[1]
	}
	for _, w := range germanTables {
		german[w[0]] = w[1]
	}
	for _, w := range germanTemplates {
		german[w[0]] = w[1]
	}
}
