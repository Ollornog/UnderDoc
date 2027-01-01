# Netzpläne und die Felder einer Seite

<p><a href="../../docs/network-plans.md">English</a> · <b>Deutsch</b></p>

Eine Seite kann **Felder** haben: kurze Angaben neben ihrem Text, jede eine Zeile (T-65, T-66, Migration 066). Zwei davon
nennen die YAML-Dateien eines **Netzplans**, den Ist- und den Soll-Plan. Die Seite zeigt den Plan dann als automatischen
Abschnitt, mit Tabellen und einem Diagramm, den Soll-Plan verglichen mit dem Ist-Plan.

## Felder

| Feld | Inhalt | Grenze |
|---|---|---|
| `category` | die Kategorie einer Idee oder eines Projekts | 80 Zeichen |
| `by` | von wem sie stammt, etwa das Kürzel einer Person | 80 Zeichen |
| `plus` | wie viele eine Idee unterstützen | eine Zahl von 0 bis 1.000.000 |
| `status` | wo sie steht | 80 Zeichen |
| `netplan` | die Datei des Ist-Netzplans, über ihre Adresse (`underdoc:<id>`) | 300 Zeichen |
| `netplan_target` | die Datei des Soll-Netzplans | 300 Zeichen |

Wer eine Seite ändern darf, setzt ihre Felder in den Einstellungen (Zahnrad), alle auf einmal; ein leeres Feld entfällt.
Kategorie, von, Plus und Status stehen unter dem Titel. Agenten setzen sie mit `set_front_matter` und `fields`
([mcp.de.md](mcp.de.md)), die API ist `PUT /api/pages/<id>/fields` mit den Feldern als JSON-Objekt. Eine Datei wird so
genannt, wie Menschen sie schreiben (`underdoc:<id>`, `/o/<id>` oder die ID); `file:<name>` ist eine Datei, die ein Import
nicht gefunden hat. Der Export schreibt die Felder als `fields:` ins Front Matter der Seite
([export.md](export.de.md)); ein Teamwiki hält sie in eigenen Schlüsseln (unten). Eine Kopie der Seite behält
ihre Felder, auch die der Seiten darunter; die Dateien ihres Netzplans sind dieselben und werden nach ihren eigenen Rechten
gelesen.

## Tabellen der Ideen und Projekte

Eine Seite der Art Übersicht (overview) oder Register listet unter ihrem Text die Seiten mit Feldern unterhalb ihres
Ordners auf (ihr eigener Ordner eingeschlossen, bis zu 20 Ebenen tief). Je Ordner gibt es einen automatischen Abschnitt,
benannt nach dem Ordner, mit einer Tabelle seiner Seiten, die Kategorie, von, Plus oder Status haben (T-66). Die Spalten
sind die Seite (ein Link), Kategorie, von, Beschreibung, Plus und Status, jeweils nur die, die in dieser Tabelle einen
Wert haben. Die Ordner stehen in ihrer Reihenfolge, die Seiten nach Titel, höchstens 200 Seiten. So listet die Startseite
eines Teamwikis seine Ideen und Projekte und die Übersicht des Ideen-Ordners dessen Ideen. Eine Seite, die nur einen
Netzplan hat, steht in keiner Tabelle.

**Rechte:** Jede Tabelle enthält nur die Seiten, die der Leser lesen darf, keine aus dem Papierkorb. Ein Ordner, den der
Leser nicht lesen darf, gibt seiner Tabelle keinen Namen („Pages with fields“). Über MCP zählt `read` die Tabellen unter den
Namen ihrer Ordner und zeigt sie mit `automatic: true`, höchstens 20 Zeilen je Tabelle, jede Seite mit ihrer Adresse.

## Der Netzplan

Eine Seite mit `netplan`, `netplan_target` oder beidem zeigt unter ihrem Text den Abschnitt **Network plan (automatic)**.
Er wird beim Anzeigen für den Leser berechnet und nie gespeichert:

- was der Plan sagt: die Basis des Soll-Plans, wie viele Zeilen er hinzufügt, entfernt und ändert, und was sich nicht lesen
  lässt;
- ein **Diagramm** (Mermaid, gezeichnet im abgeschotteten Rahmen der Diagramme, [parts.md](parts.de.md#diagramme)):
  jeder Standort ein Kasten mit seinen Routern, Firewalls, Switches und Netzen, ein Netz verbunden mit dem Gerät, an dem es
  hängt, die Kabel mit ihren Ports und die VPN-Tunnel zwischen den Standorten;
- **Tabellen**: Standorte, Netze (VLAN, Adresse, Gateway, DNS), Geräte in den Netzen, Geräte mit Ports, Kabel,
  VPN-Tunnel, WAN-Anschlüsse, Portweiterleitungen und Zugriffe.

Mit beiden Dateien sagt jede Zeile des Soll-Plans in Worten, wie sie sich zum Ist-Plan verhält: `+ neu`, `− entfällt`
(sie bleibt, wo sie stand), `~ geändert` (geänderte Zellen zeigen den alten Wert durchgestrichen, dann den neuen; über
API und MCP englisch: `+ added`, `− removed`, `~ changed`). Das
Diagramm zeigt dasselbe in den Beschriftungen, `(neu)` und `(entfällt)`, und über die Linie: dick für neu, gepunktet für
entfernt. Die Farbe trägt das nie allein. Ein Diagramm mit mehr als 300 Geräten und Netzen wird nicht gezeichnet, seine Tabellen zeigen alles.

**Rechte:** Eine Datei, die der Leser nicht lesen darf, ist dasselbe wie eine, die es nicht gibt. Der Abschnitt sagt dann
nur, dass die Datei dieses Plans nicht zu finden ist oder nicht gelesen werden darf, und zeigt nichts von ihr. Über MCP
zählt `read` den Abschnitt und zeigt mit `automatic: true` seine Tabellen, höchstens 20 Zeilen je Tabelle. Die gelesenen
Dateien gelten beim nächsten Schreiben als gelesen (T-38).

## Die YAML-Form

Die Form ist die des Teamwikis, dessen Pläne UnderDoc liest, damit sie ohne Änderung umziehen (bis auf den Schlüssel
`fmg`, siehe Geräte-Export unten). Ihre Schlüssel sind deutsch, bis auf die beiden des Geräte-Exports, die von UnderDoc
stammen. UnderDoc liest sie **streng**: Ein Schlüssel, den die Form nicht kennt, ist ein Fehler mit seiner Zeile (`line 4:
the key "farbe" is not part of the form`). Der Abschnitt zeigt dann diesen Satz statt eines Plans. Eine Datei enthält einen
Plan, höchstens 1 MiB. Das vollständige Beispiel und die Tabelle aller Schlüssel stehen in der
[englischen Fassung](../../docs/network-plans.md#the-yaml-form).

**Kurzformen:** Ein Gerät in einem Netz ist nur sein Name oder ein Objekt mit `name`, `ip`, `hinweis` und `entfaellt`; sein
`hinweis` steht in der Spalte Notiz der Gerätetabelle, wie der eines Netzes in der Netztabelle. `ports` ist eine Zahl (`8` = Ports 1 bis 8), eine Liste von
Namen oder ein Name. `portforwarding` ist `keine`, eine Weiterleitung oder eine Liste. `port` und `aussen` nehmen jeden
einzelnen Wert so, wie er geschrieben ist. Adressen gehören zum Netz (`ip`, `gw`, `dns`). Ein Port nennt nur das Netz, ein
Uplink sein Gateway (`wan.gw`). Standort-IDs und die Namen von WANs, Netzen, Geräten in einem Netz und Tunneln gibt es
jeweils nur einmal dort, wo über sie abgeglichen wird.

**Ein Soll-Plan enthält nur die Änderungen** an seiner Basis (`basis`, die Datei des Ist-Plans der Seite, über ihren
Namen). Standorte werden über `id` abgeglichen, WANs und Netze über `name` innerhalb ihres Standorts, die Geräte eines
Netzes über `name`, Tunnel über `name`. Ein Wert, den die Änderung setzt, ersetzt den der Basis. Einer, den sie weglässt,
bleibt. `entfaellt: true` nimmt den Eintrag heraus. Was sie neu nennt, kommt nach dem Rest. Listen ohne Schlüssel
(Weiterleitungen, Zugriffe, Geräte und Kabel eines Standorts, DNS-Server, die Netze eines Tunnels) werden als Ganzes
ersetzt, wo die Änderung sie hat. Ein Soll-Plan, dessen Basis nicht der Ist-Plan der Seite ist, erscheint so, wie er
geschrieben ist, und sagt das. Ohne `basis` ist der Soll-Plan ein ganzer Plan.

## Ansichten und Bilder

Ein Plan mit einem Standort zeigt sein Diagramm und seine Tabellen. Ein Plan mit mehreren Standorten zeigt je eine
Ansicht, gewählt über einen Knopf: eine **Übersicht** (Standorte und die Tunnel dazwischen) und je Standort eine Ansicht
mit eigenem Diagramm und Tabellen. Jedes Diagramm lässt sich über die Knöpfe darunter als SVG oder PNG speichern. Ein
Über MCP zeigt `read` die Tabellen des ganzen Plans, nicht je Standort, höchstens 20 Zeilen je Tabelle.

## Geräte-Export

Ein Plan kann seine Standorte aus den Firewalls eines Geräte-Exports nehmen: eine JSON-Datei, die ein Werkzeug außerhalb
von UnderDoc schreibt, höchstens 8 MiB. Der Plan nennt die Datei mit `device_export` und die gewünschten Geräte mit
`devices`. Die Datei wird **neben der Plan-Datei** unter ihrem genauen Namen gesucht und **mit den Rechten des Lesers**
gelesen: Ein Export, den der Leser nicht lesen darf, ist dasselbe wie einer, den es nicht gibt. Der Plan zeigt dann nur,
was er selbst schreibt. Ein Name, den der Export nicht oder doppelt enthält, steht über dem Plan.

Jedes Gerät wird ein Standort, ID und Name sind der Name des Geräts. Ein Standort unter `standorte` mit dieser ID liegt
darüber, so wie ein Soll-Plan über seiner Basis, und ein Soll-Plan ändert so einen Standort über seine ID oder nimmt ihn
mit `entfaellt` heraus. Ein Soll-Plan darf weitere `devices` nennen, dafür braucht er keinen eigenen `device_export`.
Ein Tunnel heißt nach dem Gerät, das ihn meldet, etwa `hq-shop (fw-hq)`.

Aus dem Gerät wird die Firewall, aus Schnittstellen mit der Rolle `wan` die WAN-Anschlüsse, aus den übrigen mit Adresse
oder Hosts (ohne Tunnel) die Netze, aus Hosts die Geräte darin, aus Nachbarn und Switches an Ports die Kabel, aus
VPN-Tunneln die Tunnel zwischen Standorten (einer, den beide Enden kennen, nur einmal) und aus weitergeleiteten Ports die
Portweiterleitungen. Die Schlüssel sind englisch und werden streng gelesen; das Format heißt `underdoc-devices/1`. Ein
vollständiges Beispiel steht in der [englischen Fassung](../../docs/network-plans.md#device-export).

## Ein Teamwiki

Der Import eines Teamwikis ([export.md](export.de.md#ein-git-markdown-wiki)) macht die Schlüssel seines Front
Matters zu Feldern: `kategorie` → category, `von` → by, `plus` → plus, `status` → status, `netzplan` → netplan,
`netzplan_soll` → netplan_target. Ein Plan wird über die Datei in der Ablage seines Bereichs gefunden (ein `datei:` vor dem
Namen entfällt), sonst bleibt er `file:<name>`. Ein Wert, den ein Feld nicht fassen kann, bleibt nur im Front Matter, mit
einer Warnung. Das Front Matter behält seine Zeilen. Der Export schreibt nur die Schlüssel zurück, deren Feld sich geändert
hat: in Anführungszeichen, wo die Zeile sie hatte, eine Datei über ihren Namen, Plus als Zahl.
