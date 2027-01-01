// SPDX-License-Identifier: MIT

// Command underdoc serves a folder of Markdown files as a read-only wiki.
//
// Configuration comes from the environment, defaults in brackets:
//
//	UNDERDOC_DIR            the folder (or the argument of serve)
//	UNDERDOC_ADDR           address of the wiki ("127.0.0.1:8080")
//	UNDERDOC_HEALTH_ADDR    address of the health endpoint ("127.0.0.1:8081")
//	UNDERDOC_SCAN_INTERVAL  how often the folder is checked for changes ("2s")
//	UNDERDOC_DEV_UI         "1" turns on the component gallery at /dev/ui
//	UNDERDOC_DEV_USER       a login that stands in for the gate, for development on one machine only
//	UNDERDOC_DATABASE_URL   PostgreSQL for accounts and what is made in the web, as a LOGIN role without rights (none:
//	                        the folder is all there is; docs/secrets.md#two-roles-of-the-database)
//	UNDERDOC_MIGRATE_DATABASE_URL  the same database as the owner of the tables, for the migrations (with the first)
//	UNDERDOC_DATABASE_URL_FILE, UNDERDOC_MIGRATE_DATABASE_URL_FILE, UNDERDOC_SECRET_KEY_FILE, UNDERDOC_SECRET_KEY_OLD_FILE
//	                        a file that holds the address or the key instead of the variable; both set stop (secrets.go)
//	UNDERDOC_TENANTS        "one" tenant, or "many", found by their host name and named by the gate (T-45, tenants.go)
//	UNDERDOC_STORE_DIR      the content store of the files, with the database (none: no files; docs/files.md)
//	UNDERDOC_FILES_MAX_SIZE, _QUOTA, _USER_QUOTA, _COLLECTION_QUOTA, _KEEP_ALL_DAYS, _KEEP_DAILY_DAYS, _KEEP_WEEKLY_DAYS
//	                        limits and how long versions are kept (docs/files.md)
//	UNDERDOC_SECRET_KEY     32 random bytes in base64 that seal secrets: passwords in the text, app passwords of Samba
//	                        (none: not offered)
//	UNDERDOC_SECRET_KEY_OLD the key before a rotation, until underdoc rekey ran (docs/secrets.md)
//	UNDERDOC_RECENTS        whether lists of what people viewed are kept: off, optin (default) or on
//	                        (docs/log-and-co-determination.md)
//	UNDERDOC_MODULES        the modules allowed, each on by default or with ":off" off by default (none: every module)
//	UNDERDOC_SOURCE_TARGETS the hosts and networks sources may reach, apart by commas (none: nothing; docs/connectors.md)
//	UNDERDOC_SKILL_DIR      a skill the MCP server hands its agents, see skill.go and docs/mcp.md (none: no skill)
//	UNDERDOC_OFFICE_URL     the optional Office module for previews, a Gotenberg service (none: no Office previews)
//	UNDERDOC_TEXT_WAYS, _TEXT_MAX_SIZE, UNDERDOC_TESSERACT, UNDERDOC_AI_OCR_PAGES_USER, _TENANT
//	                        how the text of files is read for the search (docs/files.md)
//	UNDERDOC_SEARCH_*       the search service, see search.go and docs/search.md
//	UNDERDOC_GATE_*, UNDERDOC_ADMIN_ROLE, UNDERDOC_DELEGATE_ROLE
//	                        the sign-in gate and its client, see gate.go and docs/sign-in.md
//	UNDERDOC_GATE_URL, UNDERDOC_GATE_SERVICE_KEY_FILE, UNDERDOC_ACCOUNTS_ROLES, UNDERDOC_APPROVALS
//	                        accounts and approvals through the gate, see gateapi.go and docs/accounts.md
//
// Export, import and tenants need the database (docs/export.md, docs/tenants.md). --tenant names the tenant, Main
// without it:
//
//	underdoc export [--tenant <id>] <dir>                          every collection as normal files, private notes under private/<login>/
//	underdoc import [--tenant <id>] --owner <login> <dir> <title>  a folder of Markdown files as a new collection of that account
//	underdoc import [--tenant <id>] --into <object> [--plain] --owner <login> <zip> [<title>]  a zip of Markdown folders as a folder under that object
//	underdoc import [--tenant <id>] --files --owner <login> <dir>  the files/ of an export, with UNDERDOC_STORE_DIR (docs/files.md)
//	underdoc import [--tenant <id>] --backup --owner <login> <dir> a whole export back: groups, collections with their owners, private notes, files
//	underdoc tenant add <id> <name>                                a new, empty tenant, reached at <id>.<domain>
//	underdoc account [--tenant <id>] list                         every account, with the lasting ID of the gate it is bound to
//	underdoc account [--tenant <id>] bind <key|login> <remote-id> an account made before ADR-32 bound to its person in the gate
//	underdoc account [--tenant <id>] add <remote-id> <login> <name>  an account bound to its person in the gate before
//	                                                               the first sign-in, without an administrator's mark
//	underdoc account [--tenant <id>] adopt [--dry-run]             an account for each the gate's account API shows UnderDoc
//	underdoc admin [--tenant <id>] grant|revoke <remote-id>        the emergency access: marks the account of that lasting ID as an
//	                                                               administrator, or takes the mark back
//	underdoc reindex [--tenant <id>]                               everything of a tenant queued for the search service again
//	underdoc samba-users [--tenant <id>] remove                    every Samba user of a tenant removed: the migration between app
//	                                                               passwords and a domain (T-42, docs/samba.md)
//	underdoc trash [--tenant <id>] repair [--dry-run]              every object alive below something in the trash put into
//	                                                               the trash after it (T-52, docs/rights.md)
//	underdoc log [--tenant <id>] check [--head <seq>:<hash>]       the hash chain of the class audit walked: what was
//	                                                               deleted or changed outside the retention (T-134), and
//	                                                               whether the head an earlier check named still holds (M12)
//	underdoc rekey                                                 every sealed value of every tenant sealed again under
//	                                                               UNDERDOC_SECRET_KEY, opened with UNDERDOC_SECRET_KEY_OLD
//
// People sign in only through the gate in front, TinySesam, whose Go client checks what it passes on (ADR-32,
// docs/sign-in.md). UnderDoc binds to loopback unless told otherwise.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Ollornog/UnderDoc/internal/account"
	"github.com/Ollornog/UnderDoc/internal/connector"
	// The kinds of connector that come with UnderDoc register themselves (docs/connectors.md); a build of one's own
	// imports its private kinds next to them.
	_ "github.com/Ollornog/UnderDoc/internal/connector/builtin"
	"github.com/Ollornog/UnderDoc/internal/db"
	"github.com/Ollornog/UnderDoc/internal/feeds"
	filetype "github.com/Ollornog/UnderDoc/internal/files"
	"github.com/Ollornog/UnderDoc/internal/folder"
	"github.com/Ollornog/UnderDoc/internal/library"
	"github.com/Ollornog/UnderDoc/internal/module"
	"github.com/Ollornog/UnderDoc/internal/share"
	"github.com/Ollornog/UnderDoc/internal/sheet"
	"github.com/Ollornog/UnderDoc/internal/store"
	"github.com/Ollornog/UnderDoc/internal/tenant"
	"github.com/Ollornog/UnderDoc/internal/vault"
	"github.com/Ollornog/UnderDoc/internal/version"
	"github.com/Ollornog/UnderDoc/internal/web"
)

const (
	usage             = "usage: underdoc serve [folder] | underdoc export [--tenant <id>] <dir> | underdoc import [--tenant <id>] [--archived] --owner <login> <dir> <title> | underdoc import [--tenant <id>] --files --owner <login> <dir> | underdoc import [--tenant <id>] --backup --owner <login> <dir> | underdoc export [--tenant <id>] --wiki [--history --as <login>] <dir> | underdoc import [--tenant <id>] --into <object> [--plain] --owner <login> <zip> [<title>] | underdoc import [--tenant <id>] --wiki [--archived] [--dry-run] [--ref <name>] [--versions <n>] --owner <login> <dir> [<title>] | underdoc import [--tenant <id>] --wiki --compare [--archived] [--ref <name>] <dir> [<title>] | underdoc tenant add <id> <name> | underdoc account [--tenant <id>] list | underdoc account [--tenant <id>] bind <key|login> <remote-id> | underdoc account [--tenant <id>] add <remote-id> <login> <name> | underdoc account [--tenant <id>] adopt [--dry-run] | underdoc admin [--tenant <id>] grant|revoke <remote-id> | underdoc reindex [--tenant <id>] | underdoc samba-users [--tenant <id>] remove | underdoc trash [--tenant <id>] repair [--dry-run] | underdoc log [--tenant <id>] check [--head <seq>:<hash>] | underdoc rekey | underdoc probe | underdoc version"
	defaultAddr       = "127.0.0.1:8080"
	defaultHealthAddr = "127.0.0.1:8081"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the command and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	var err error
	switch {
	case args[0] == "version" && len(args) == 1:
		fmt.Fprintln(stdout, "underdoc", version.Version)
	case args[0] == "probe" && len(args) == 1:
		err = web.Probe(context.Background(), env("UNDERDOC_HEALTH_ADDR", defaultHealthAddr))
	case args[0] == "serve" && len(args) <= 2:
		dir := os.Getenv("UNDERDOC_DIR")
		if len(args) == 2 {
			dir = args[1]
		}
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
		defer stop()
		err = serve(ctx, dir, stdout)
	case args[0] == "import" && slices.Contains(args, "--backup"):
		// UnderDoc's own backup as a whole (T-75): the groups, every collection for its owner, the private notes, the files.
		ctx, rest, terr := tenantFlag(context.Background(), slices.DeleteFunc(slices.Clone(args[1:]), func(a string) bool { return a == "--backup" }))
		owner, rest, ok := ownerFlag(rest)
		if terr != nil || !ok || len(rest) != 1 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		err = importBackup(ctx, owner, rest[0], stdout, stderr)
	case args[0] == "import" && slices.Contains(args, "--files"):
		ctx, rest, terr := tenantFlag(context.Background(), slices.DeleteFunc(slices.Clone(args[1:]), func(a string) bool { return a == "--files" }))
		owner, rest, ok := ownerFlag(rest)
		if terr != nil || !ok || len(rest) != 1 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		err = importFiles(ctx, owner, rest[0], stdout, stderr, nil)
	case args[0] == "reindex":
		ctx, rest, terr := tenantFlag(context.Background(), args[1:])
		if terr != nil || len(rest) != 0 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		err = reindex(ctx, stdout)
	case args[0] == "import" && slices.Contains(args, "--wiki") && slices.Contains(args, "--compare"):
		// What this instance holds of a wiki, compared with the wiki (T-190); it needs no owner, it changes nothing.
		archived := slices.Contains(args, "--archived")
		ctx, rest, terr := tenantFlag(context.Background(), slices.DeleteFunc(slices.Clone(args[1:]), func(a string) bool {
			return a == "--wiki" || a == "--compare" || a == "--archived"
		}))
		ref, rest, rok := takeFlag(rest, "ref")
		if terr != nil || !rok || len(rest) < 1 || len(rest) > 2 || slices.ContainsFunc(rest, func(a string) bool { return strings.HasPrefix(a, "-") }) {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		title := ""
		if len(rest) == 2 {
			title = rest[1]
		}
		err = compareWiki(ctx, rest[0], title, ref, archived, stdout, stderr)
	case args[0] == "import" && slices.Contains(args, "--wiki"):
		// A Git Markdown wiki (T-28): one space, or the spaces its manifest names.
		archived, dry := slices.Contains(args, "--archived"), slices.Contains(args, "--dry-run")
		ctx, rest, terr := tenantFlag(context.Background(), slices.DeleteFunc(slices.Clone(args[1:]), func(a string) bool {
			return a == "--wiki" || a == "--archived" || a == "--dry-run"
		}))
		ref, rest, rok := takeFlag(rest, "ref")
		// --versions: how many states of its Git history a page brings at most, the newest; 0 is all (T-189).
		limit, rest, vok := takeFlag(rest, "versions")
		versions := 2000
		if vok && limit != "" {
			n, err := strconv.Atoi(limit)
			if err != nil || n < 0 {
				vok = false
			}
			versions = n
			if n == 0 {
				versions = -1
			}
		}
		owner, rest, ok := ownerFlag(rest)
		if terr != nil || !rok || !vok || !ok || len(rest) < 1 || len(rest) > 2 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		title := ""
		if len(rest) == 2 {
			title = rest[1]
		}
		err = importWiki(ctx, owner, rest[0], title, ref, archived, dry, versions, stdout, stderr)
	case args[0] == "export" && slices.Contains(args, "--wiki"):
		// With --history the pages go out with their versions as Git commits, as the person --as may read them (T-123).
		history := slices.Contains(args, "--history")
		ctx, rest, terr := tenantFlag(context.Background(), slices.DeleteFunc(slices.Clone(args[1:]), func(a string) bool { return a == "--wiki" || a == "--history" }))
		as, rest, aok := takeFlag(rest, "as")
		if terr != nil || !aok || len(rest) != 1 || history != (as != "") {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		err = exportWikiAs(ctx, rest[0], as, stdout, stderr)
	case args[0] == "export":
		ctx, rest, terr := tenantFlag(context.Background(), args[1:])
		if terr != nil || len(rest) != 1 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		err = export(ctx, rest[0], stdout, stderr)
	case args[0] == "import" && slices.ContainsFunc(args, func(a string) bool { return a == "--into" || strings.HasPrefix(a, "--into=") }):
		plain := slices.Contains(args, "--plain")
		ctx, rest, terr := tenantFlag(context.Background(), slices.DeleteFunc(slices.Clone(args[1:]), func(a string) bool { return a == "--plain" }))
		into, rest, okInto := takeFlag(rest, "into")
		owner, rest, ok := ownerFlag(rest)
		if terr != nil || !ok || !okInto || into == "" || len(rest) < 1 || len(rest) > 2 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		title := ""
		if len(rest) == 2 {
			title = rest[1]
		}
		err = importZip(ctx, owner, into, rest[0], title, plain, stdout, stderr)
	case args[0] == "import":
		// --archived makes the new space archived (T-34), as an export of an archived space says by itself.
		archived := slices.Contains(args, "--archived")
		ctx, rest, terr := tenantFlag(context.Background(), slices.DeleteFunc(slices.Clone(args[1:]), func(a string) bool { return a == "--archived" }))
		owner, rest, ok := ownerFlag(rest)
		if terr != nil || !ok || len(rest) != 2 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		err = importTree(ctx, owner, rest[0], rest[1], archived, stdout, stderr)
	case args[0] == "samba-users":
		ctx, rest, terr := tenantFlag(context.Background(), args[1:])
		if terr != nil || len(rest) != 1 || rest[0] != "remove" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		err = removeSambaUsers(ctx, stdout)
	case args[0] == "trash":
		dryRun := slices.Contains(args, "--dry-run")
		ctx, rest, terr := tenantFlag(context.Background(), slices.DeleteFunc(slices.Clone(args[1:]), func(a string) bool { return a == "--dry-run" }))
		if terr != nil || len(rest) != 1 || rest[0] != "repair" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		err = repairTrash(ctx, dryRun, stdout)
	case args[0] == "log":
		ctx, rest, terr := tenantFlag(context.Background(), args[1:])
		before := len(rest)
		head, rest, hok := takeFlag(rest, "head")
		var kept *db.ChainHead
		// A head given is never dropped, an empty one neither: "0:" is the head of a chain without a place.
		if hok && len(rest) < before {
			h, herr := db.ParseChainHead(head)
			if herr != nil {
				fmt.Fprintln(stderr, herr)
				return 2
			}
			kept = &h
		}
		if terr != nil || !hok || len(rest) != 1 || rest[0] != "check" {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		err = checkLog(ctx, kept, stdout)
	case args[0] == "rekey" && len(args) == 1:
		err = rekey(context.Background(), stdout)
	case args[0] == "tenant" && len(args) == 4 && args[1] == "add":
		err = addTenant(context.Background(), args[2], args[3], stdout)
	case args[0] == "account" || args[0] == "admin":
		ctx, rest, terr := tenantFlag(context.Background(), args[1:])
		if terr != nil || !accountCommand(args[0], rest) {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		err = accountsCommand(ctx, args[0], rest, stdout)
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "underdoc:", err)
		return 1
	}
	return 0
}

func serve(ctx context.Context, dir string, stdout io.Writer) error {
	if dir == "" {
		return fmt.Errorf("no folder: set UNDERDOC_DIR or pass it to serve")
	}
	interval, err := time.ParseDuration(env("UNDERDOC_SCAN_INTERVAL", "2s"))
	if err != nil || interval <= 0 {
		return fmt.Errorf("UNDERDOC_SCAN_INTERVAL: a positive duration is expected, like 2s")
	}
	log := slog.New(slog.NewJSONHandler(stdout, nil))
	lib := library.NewStore(folder.New(dir), log)
	if err := lib.Refresh(); err != nil {
		return err
	}
	options := web.Options{
		DevUI:   os.Getenv("UNDERDOC_DEV_UI") == "1",
		Tenants: env("UNDERDOC_TENANTS", tenant.ModeOne),
	}
	readTenants(&options, log)
	if gate := os.Getenv("UNDERDOC_GATE"); gate == "off" {
		return fmt.Errorf("UNDERDOC_GATE=off: the gate is the only way in since ADR-32, so nobody could sign in; remove the setting")
	} else if gate != "" {
		log.Warn("UNDERDOC_GATE is gone with ADR-32: the gate is the only way in; remove the setting")
	}
	if options.Modules, err = module.ParsePolicy(os.Getenv("UNDERDOC_MODULES"), pluginModules()...); err != nil {
		return err
	}
	targets, err := connector.ParseTargets(os.Getenv(connector.TargetsEnv))
	if err != nil {
		return err
	}
	connector.SetTargets(targets)
	// Feeds have a list of their own (ADR-40): empty, the server fetches none and nobody subscribes.
	if options.FeedTargets, err = connector.ParseFeedTargets(os.Getenv(connector.FeedTargetsEnv)); err != nil {
		return err
	}
	options.Plugins = plugins
	if options.Skill, err = readSkill(log); err != nil {
		return err
	}
	gateConfig, err := readGateConfig(log)
	if err != nil {
		return err
	}
	gateConfig.Tenants = options.Tenants == tenant.ModeMany
	if options.GateClient, err = account.NewGate(gateConfig); err != nil {
		return fmt.Errorf("gate: %w", err)
	}
	keys, err := vaultKeys()
	if err != nil {
		return err
	}
	options.Vault = keys
	if !keys.Ready() {
		log.Info(vault.KeyEnv + " is not set: passwords in the text and Samba are not offered")
	}
	if keys.Rotating() {
		log.Warn(vault.OldKeyEnv + " is set: run underdoc rekey, then remove it")
	}
	searching, err := readSearchConfig()
	if err != nil {
		return err
	}
	healthy := lib.Healthy
	build := web.Build{Revision: version.Rev()}
	urls, err := databaseURLs()
	if err != nil {
		return err
	}
	if urls.App != "" {
		database, err := openDB(ctx, urls)
		if err != nil {
			return err
		}
		defer database.Close()
		options.DB = database
		if build.Schema, err = database.SchemaVersion(ctx); err != nil {
			return fmt.Errorf("database: %w", err)
		}
		healthy = func() bool { return lib.Healthy() && database.Healthy(context.Background()) }
		// The service accounts an administrator allowed are marked before the first request (B-3), so every decision
		// about them holds, also one about an account that has not signed in since.
		if err := database.SetServiceAccounts(ctx, gateConfig.ServiceAccounts); err != nil {
			return fmt.Errorf("service accounts: %w", err)
		}
		// The trash belongs to Documents: where that is off, its trash is not emptied (ADR-25). Signing in and the log
		// expire in every tenant (ADR-29).
		go database.KeepTrash(ctx, time.Hour, web.ModuleOn(database, options.Modules, module.Documents), trashFailure(log))
		// The trash of lists empties itself where the module Lists is on (T-184).
		listDays, err := readListTrashDays()
		if err != nil {
			return err
		}
		database.SetListTrashDays(listDays)
		// What the instance does not keep of the lists of what was viewed goes before the first request (T-225).
		recents, err := readRecentsMode()
		if err != nil {
			return err
		}
		database.SetRecents(recents)
		if err := database.DropRecents(ctx); err != nil {
			return fmt.Errorf("lists of what was viewed: %w", err)
		}
		go database.KeepListTrash(ctx, time.Hour, web.ModuleOn(database, options.Modules, module.Lists), func(err error) {
			log.Error("emptying the trash of lists failed", slog.String("error", err.Error()))
		})
		// The feeds of the module News are fetched on a schedule, in each tenant that has it on, through their own list
		// (ADR-40).
		if options.Modules.Allows(module.News) && !options.FeedTargets.Empty() {
			go feeds.Job{Store: database, Client: options.FeedTargets.Client(), On: web.ModuleOn(database, options.Modules, module.News), Log: log}.Run(ctx)
		}
		// What search learning keeps expires whether the module is on or not (T-25).
		go database.KeepSearches(ctx, 5*time.Minute, func(err error) { log.Error("expiring the searches kept failed", slog.String("error", err.Error())) })
		files, err := readFilesConfig()
		if err != nil {
			return err
		}
		if files.Dir != "" {
			if options.Store, err = store.Open(files.Dir); err != nil {
				return fmt.Errorf("content store: %w", err)
			}
			database.SetLimits(files.Limits)
			// One cache of spreadsheets for the web and the search, set before the indexers start (ADR-31).
			options.Sheets = sheet.NewCache(options.Store, log)
			database.SetSheets(options.Sheets)
			if office := os.Getenv("UNDERDOC_OFFICE_URL"); office != "" {
				options.Office = officeModule(office)
			}
			filesOn := web.ModuleOn(database, options.Modules, module.Files)
			go keepFiles(ctx, database, options.Store, files.Retention, time.Hour, filesOn, log)
			text, err := readTextConfig()
			if err != nil {
				return err
			}
			options.TextWays = text.Ways
			worker := textWorker{db: database, store: options.Store, config: text, on: filesOn, log: log}
			if text.Tesseract != "" {
				worker.ocr = filetype.Tesseract{Path: text.Tesseract}
				options.OCR = worker.ocr
			}
			if text.Ways.Server || text.Ways.AI {
				go worker.run(ctx, 5*time.Second)
			}
			sambaConfig, on, err := readSambaConfig()
			if err != nil {
				return err
			}
			if on {
				if options.Share, err = share.New(database, options.Store, keys, sambaConfig, log); err != nil {
					return err
				}
				// App passwords and a domain are never mixed: a tenant holding Samba users of the other mode stops the
				// start, loudly (T-42).
				if err := options.Share.CheckModes(ctx); err != nil {
					return err
				}
				options.Share.Start(ctx)
				log.Info("samba: the working copy runs", slog.String("dir", sambaConfig.Dir))
			}
		} else if os.Getenv("UNDERDOC_SAMBA") != "" {
			return fmt.Errorf("samba needs the content store (UNDERDOC_STORE_DIR)")
		}
		options.Search = startSearch(ctx, searching, database, lib, log)
	} else if searching.engine != "" {
		log.Warn("the search service needs the database (UNDERDOC_DATABASE_URL); the folder is searched in memory")
	}
	if login := os.Getenv("UNDERDOC_DEV_USER"); login != "" {
		// It stands for the account with the lasting ID 1 of a gate, an administrator.
		options.DevUser = &account.User{ID: "1", RemoteID: "1", Login: login, Name: login, Groups: []string{options.GateClient.AdminRole()}}
		log.Warn("UNDERDOC_DEV_USER is set: every request counts as signed in, never use this behind a real gate", slog.String("user", login))
	}
	if options.Gate, err = readGateAPI(ctx, options.GateClient, log); err != nil {
		return err
	}
	if options.Gate != nil && options.DB == nil {
		return errors.New("the accounts and approvals of the gate need the database (UNDERDOC_DATABASE_URL)")
	}
	handler, err := web.New(lib, log, options)
	if err != nil {
		return err
	}
	go lib.Run(ctx, interval)
	log.Info("start", slog.String("version", version.Version), slog.String("revision", build.Revision), slog.Int("schema", build.Schema))
	return web.Serve(ctx, log,
		web.NewServer(env("UNDERDOC_ADDR", defaultAddr), handler, log),
		web.NewServer(env("UNDERDOC_HEALTH_ADDR", defaultHealthAddr), web.Health(healthy, build), log))
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// addTenant makes a new, empty tenant.
func addTenant(ctx context.Context, tenantID, name string, stdout io.Writer) error {
	database, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer database.Close()
	t, err := database.CreateTenant(ctx, tenantID, name)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "tenant %s (%s) is there\n", t.ID, t.Name)
	return nil
}
