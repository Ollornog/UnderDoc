# Network plans and the fields of a page

<p><b>English</b> · <a href="../i18n/docs/network-plans.de.md">Deutsch</a></p>

A page can hold **fields**: short facts besides its text, each one line (T-65, T-66, migration 066). Two of them name
the YAML files of a **network plan**, the actual one and the target; the page then shows the plan as an automatic
section, tables and a diagram, with the target compared against the actual plan.

## Fields

| Field | Holds | Limit |
|---|---|---|
| `category` | the category of an idea or a project | 80 characters |
| `by` | who it is from, such as a code of a person | 80 characters |
| `plus` | who backs an idea: the short names of the people, each counted once however it is written | 500 names of 80 characters |
| `status` | where it stands | 80 characters |
| `owner` | who owns the piece of work, such as a code of a person | 80 characters |
| `progress` | how far it is, in words or as a share | 200 characters |
| `next_step` | what comes next, a sentence | 500 characters |
| `netplan` | the file of the actual network plan, by its address (`underdoc:<id>`) | 300 characters |
| `netplan_target` | the file of the target network plan | 300 characters |
| `lists` | on an overview or a register: turns its tables on, `here` for the pages below its own folder, or a folder by its address | 300 characters |
| `lists_sort` | the order of the rows of those tables (below) | 300 characters, 5 columns |

Whoever may change a page sets its fields in its settings (the gear), all at once; an empty one goes. Plus is typed with
the names apart by commas, the whole in square brackets or not. Category, by, plus (how many, then who), status, owner
and progress show under the title, the next step in a line of its own below them (T-194); a data block whose source is
pages lists them across folders and spaces ([data-pages.md](data-pages.md)). `lists` and `lists_sort` are offered in the settings of an overview or a register only. Until B-19 plus
was a count; a count stored then reads as no one, never as a person of that name. Agents set them with `set_front_matter` and `fields` ([mcp.md](mcp.md)); the API is
`PUT /api/pages/<id>/fields` with the fields as a JSON object. A file is named as people write it (`underdoc:<id>`,
`/o/<id>` or the ID); `file:<name>` is a file an import has not found. The export writes them as `fields:` in the front
matter of the page ([export.md](export.md)); a team wiki keeps them in its own keys (below). A copy of the page keeps
its fields, those of the pages below it too; the files of its network plan are the same ones, read by their own rights.

## Tables of ideas and projects

A page of the kind overview or register whose field `lists` turns them on lists, below its text, the pages below its
folder (`here`) or below the folder `lists` names, down to 20 levels: one automatic section per folder, named by the
folder, holding a table of its pages (T-66, B-19). Every page below is listed, whatever fields it holds, except the
overview itself and the pages of the kind overview; an overview without `lists` shows no table, so a wiki where nearly
every page has a status does not fill its overviews with them. The columns are the page (a link), category, by,
description, plus (how many back it, then who) and status, those that hold a value in that table; the folders come in
their order, the pages by title, or in the order of `lists_sort` within each folder; at most 200 pages, the first by
title. So the overview of the folder of ideas lists its ideas, and a start page that names the folder of the projects
its projects.

**The order** (`lists_sort`) is one line of columns apart by commas, the first deciding first: `column` rising,
`-column` falling, `column=value` the pages whose cell is the value first. The columns are `title`, `category`, `by`,
`description`, `plus` (by how many back a page) and `status`. Cells that both are numbers compare as numbers, others as
text without regard to case, and an empty cell comes last either way. The ideas of a team wiki, open ones first and
those most backed first, are `status=open, -plus, title`; its projects by category, then title, `category, title`.

**Rights:** each table holds only the pages the reader may read, none in the trash; a folder the reader may not read
gives its table no name ("Pages with fields"). Through MCP, `read` counts the tables by the names of their folders and
shows them with `automatic: true`, at most 20 rows each, each page by its address.

## The network plan

A page with `netplan`, `netplan_target` or both shows the section **Network plan (automatic)** below its text, computed
when it shows, for its reader, never stored:

- what the plan says: the base of the target, how many rows the target adds, removes and changes, and what cannot be read;
- a **diagram** (Mermaid, drawn in the sandboxed frame of the diagrams, [parts.md](parts.md#diagrams)): each site a
  box with its routers, firewalls, switches and networks, a network joined to the box it hangs on, the cables with their
  ports, and the VPN tunnels between sites;
- **tables**: sites, networks (VLAN, address, gateway, DNS), devices in the networks, boxes, cables, VPN tunnels, WAN
  uplinks, port forwardings and accesses.

With both files, each row of the target says in words how it compares: `+ added`, `− removed` (it stays where it stood),
`~ changed` (the changed cells show the old value struck through, then the new one). The diagram marks the same in its
labels, `(new)` and `(removed)`, and by the line: a thick one for new, a dotted one for removed. Colour never carries
it alone. A diagram of more than 300 boxes and networks is not drawn, its tables show it all.

**Rights:** a file the reader may not read is the same as one that is not there: the section says only that the file
of that plan is not to be found or may not be read, and shows nothing of it. Through MCP, `read` counts the section and
shows its tables with `automatic: true`, at most 20 rows each; the files read count as read for the next write (T-38).

## The YAML form

The form is the one of the team wiki whose plans UnderDoc reads, so they move without a change (but for the key `fmg`,
see the device export below); its keys are German, but for the two of the device export, which are UnderDoc's own.
UnderDoc reads it **strictly**: a key the form does not know is an error with its line (`line 4: the key "farbe" is not
part of the form`), and the section shows that sentence instead of a plan. A file holds one plan, at most 1 MiB.

```yaml
titel: Network of the example company
device_export: devices.json # a device export beside this file (below)
devices: [fw-hq, fw-shop]   # the devices of it that each make a site
basis: actual.yaml          # only in a target plan: the actual plan its changes go on
vpn:
  typ: ipsec
  tunnel:
    - {name: hq-shop, a: hq, b: shop, netze: ["office <> shop"]}   # a and b are site ids
standorte:
  - id: hq
    name: Head office
    rolle: main
    hinweis: rack in room 1
    extern: false
    vpn_dns: vpn.example.org      # a name that follows the active line
    internet: {leitung: fibre, wan: wan1}
    router: {name: rt-hq, modell: M1, ports: 4, portforwarding: keine}
    firewall: {name: fw-hq, ports: [lan1, lan2, dmz], portforwarding: [443 to web], dns: [192.0.2.53]}
    wan:
      - {name: wan1, leitung: fibre, ip: fix 203.0.113.10, gw: 203.0.113.1, dyndns: hq.example.net,
         rolle: main, netz: transfer, bridge: true, router: {name: rt-hq}, ueber: [{name: ont-1}]}
    netze:
      - name: office
        an: router                # the box it hangs on: "router", or empty for the firewall
        vlan: 10
        ip: 192.0.2.0/25
        gw: 192.0.2.1
        dns: [192.0.2.53]
        kunde: false
        zweite_ip_auf: fw-hq
        geraete: [printer-1, {name: nas-1, ip: 192.0.2.20, hinweis: second shelf}]
    weiterleitungen: [{name: web, wan: wan1, router: rt-hq, ziel: 192.0.2.30, port: 443}]
    zugriffe: [{name: support, von: vendor, ziel: nas-1, port: 22, weg: nat, aussen: yes}]
    physisch:
      geraete: [{name: sw-hq, rolle: switch, ports: 24}]
      kabel: [{a: fw-hq, b: sw-hq, ports: lan1 <> 24, netze: [office], untagged: office, geraete: [printer-1], hinweis: blue}]
```

| Part | Keys |
|---|---|
| plan | `titel`, `device_export`, `devices` (list), `basis`, `vpn` (`typ`, `tunnel`), `standorte` (list) |
| tunnel | `name`, `a`, `b`, `netze` (list of `X` or `X <> Y`), `entfaellt` |
| site | `id`, `name`, `rolle`, `hinweis`, `extern`, `vpn_dns`, `internet` (`leitung`, `wan`), `router`, `firewall`, `wan`, `netze`, `weiterleitungen`, `zugriffe`, `physisch` (`geraete`, `kabel`), `entfaellt` |
| WAN | `name` (the port, such as `wan1`), `leitung`, `ip` (`fix <address>` or `dynamisch`), `gw`, `dyndns`, `rolle`, `netz`, `bridge`, `hinweis`, `router` (a box), `ueber` (boxes), `entfaellt` |
| network | `name`, `an`, `vlan` (a number), `ip`, `gw`, `dns` (list), `kunde`, `zweite_ip_auf`, `hinweis`, `geraete`, `entfaellt` |
| device in a network | its name alone, or `name`, `ip`, `hinweis` (shown in the column Note of the devices, as the one of a network), `entfaellt` |
| box | `name`, `rolle`, `modell`, `hinweis`, `kunde`, `dns` (list), `ports`, `portforwarding` |
| cable | `a`, `b`, `ports`, `netze` (list), `untagged`, `geraete` (list of names), `hinweis` |
| forwarding | `name`, `wan`, `router`, `ziel`, `port` |
| access | `name`, `von`, `ziel`, `port`, `weg` (`route` or `nat`), `aussen` |

**Short forms:** a device is its name alone or a mapping; `ports` is a number (`8` = ports 1 to 8), a list of names or
one name; `portforwarding` is `keine`, one forwarding or a list; `port` and `aussen` take any single value as written.
Addresses belong to the network (`ip`, `gw`, `dns`); a port names only the network, an uplink its gateway (`wan.gw`).
Site ids, and the names of WANs, networks, devices in a network and tunnels, are each there once where they are matched.

**A target plan holds only the changes** on its base (`basis`, the file of the actual plan of the page by its name):
sites match by `id`, WANs and networks by `name` within their site, the devices of a network by `name`, tunnels by
`name`. A value the change sets replaces the base's; one it leaves out keeps it; `entfaellt: true` takes the entry out;
what it names anew comes after the rest. Lists without a key (forwardings, accesses, boxes and cables of a site, DNS
servers, the networks of a tunnel) are replaced as a whole where the change has them. A target whose base is not the
actual plan of the page shows as written, and says so. Without `basis` the target is a whole plan.

## Views and pictures

A plan of one site shows its diagram and tables. A plan of several sites shows one view at a time, picked by a button:
an **overview** (the sites and the tunnels between them) and a view per site with its own diagram and tables. Every
diagram is saved as SVG or PNG by the buttons under it. Through MCP, `read` shows the tables of the whole plan, not by
site, at most 20 rows each.

## Device export

A plan can take its sites from the firewalls of a device export: a JSON file that a tool outside UnderDoc writes, at
most 8 MiB. The plan names the file with `device_export` and the devices it wants with `devices`. The file is looked
for **beside the plan file**, by its exact name, and **read with the rights of the reader**: an export the reader may
not read is the same as one that is not there, and the plan then shows only what it writes itself. A name the export
does not hold, or holds twice, is said above the plan.

Each device makes a site; its ID and name are the name of the device, so a site of `standorte` with that ID goes over
it, as a target plan goes over its base (above), and a target plan changes such a site by its ID or takes it out with
`entfaellt`. A target plan may name more `devices`; it needs no `device_export` of its own for them. A tunnel is named
with the device that tells it, such as `hq-shop (fw-hq)`.

| From | Comes |
|---|---|
| the device | the firewall of the site with its model and ports; firmware and errors of the export as its note |
| interfaces of the role `wan` | WAN uplinks, with DynDNS names and the place in the choice between uplinks |
| other interfaces with an address or hosts, no tunnels | networks by their alias or name; an address `192.0.2.1/24` gives the network and its gateway |
| hosts of an interface | devices in the network |
| neighbours and switches heard on ports | cables; one between two devices of the plan once |
| VPN tunnels | tunnels between sites, the peer by its name or an address of an interface; one both ends know once |
| forwarded ports | port forwardings |

Names that would be there twice get the interface, address or a number behind them.

The keys are English and read strictly; an unknown key, or another `format`, is an error:

```json
{"format": "underdoc-devices/1", "as_of": "2026-01-01", "devices": [{
  "name": "fw-hq", "group": "main", "model": "M1", "firmware": "1.2", "serial": "S1", "source": "",
  "groups": [], "errors": [],
  "interfaces": [{"name": "lan1", "alias": "office", "parent": "", "ip": "192.0.2.1/24", "mode": "static",
    "role": "lan", "status": "up", "type": "physical", "vlan": 10, "public": false, "members": [], "secondary_ips": [],
    "hosts": [{"hostname": "printer-1", "ip": "192.0.2.20", "mac": "", "source": "", "vendor": "", "os": ""}]}],
  "ports": [{"name": "port1", "alias": "", "interface": "lan1", "switch": "", "link": "up", "duplex": "full",
    "medium": "copper", "mac": "", "speed": 1000,
    "neighbors": [{"system": "sw-hq", "chassis_id": "", "management_ip": "", "port": "24",
      "port_description": "", "description": ""}]}],
  "sdwan": {"active": true, "members": [{"interface": "wan1", "zone": "out", "priority": 1}]},
  "ddns": [{"interface": "wan1", "name": "hq.example.net", "service": "", "kind": ""}],
  "vpn": [{"name": "hq-shop", "interface": "wan1", "type": "static", "peer": "fw-shop", "peer_ip": "203.0.113.20",
    "state": "up", "auto_negotiate": true, "passive": false,
    "selectors": [{"name": "office", "local": ["192.0.2.0/24"], "remote": ["198.51.100.0/24"]}]}],
  "forwards": [{"name": "web", "interface": "wan1", "external_ip": "203.0.113.10", "external_port": "443",
    "target_ip": "192.0.2.30", "target_port": "443", "protocol": "tcp"}]
}]}
```

Every key may be left out. The numbers are `vlan`, `speed` and `priority`; ports of tunnels and forwardings are text.

## A team wiki

The import of a team wiki ([export.md](export.md#a-git-markdown-wiki)) makes the keys of its front matter the fields:
`kategorie` → category, `von` → by, `plus` → plus, `status` → status, `owner` → owner, `fortschritt` → progress,
`naechster-schritt` → next_step, `netzplan` → netplan, `netzplan_soll` →
netplan_target, `lists` → lists, `lists_sort` → lists_sort, a plan by the file of the store of its space (`datei:` before
the name goes), else `file:<name>`. Plus is a list of short names apart by commas, in square brackets or not, each
counted once; a number there is a count, not people. A team wiki decides by its folders which overviews show tables, so
who moves it in writes `lists: here` into the front matter of those overviews. A value a field cannot hold stays in the
front matter only, with a warning. The front matter keeps its lines; the export writes back only the keys whose field
changed, in quotes where the line had them, a file by its name, plus as names apart by commas, in square brackets where
the line had them.
