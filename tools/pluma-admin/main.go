// Command pluma-admin manages who may log in to the server and issues login
// codes when they cannot be delivered in the app (task 001, closed
// registration). It talks to MySQL and Redis with the bff config.
//
// Usage:
//
//	pluma-admin [-f bff.yaml] allowlist add <phone> [note...]
//	pluma-admin [-f bff.yaml] allowlist remove <phone>
//	pluma-admin [-f bff.yaml] allowlist list
//	pluma-admin [-f bff.yaml] login-code <phone> [request-id]
//	pluma-admin [-f bff.yaml] login-unblock <phone|ip>
//	pluma-admin [-f bff.yaml] state-raise -by <margin> [-user <id>]
//	pluma-admin [-f bff.yaml] state-export-legacy -margin <margin>
//	pluma-admin [-f bff.yaml] verify-pts [-after <pts>] <user id>
//	pluma-admin [-f bff.yaml] verify-seq [-after <seq>] <user id>
//	pluma-admin [-f bff.yaml] outbox list [-state <state>] [-user <id>] [-limit <n>]
//	pluma-admin [-f bff.yaml] outbox replay -user <id>
//	pluma-admin [-f bff.yaml] outbox discard -id <event id>
//	pluma-admin [-f bff.yaml] password reset <phone>
//	pluma-admin [-f bff.yaml] bot create <username> <name...> [-owner <phone>]
//	pluma-admin [-f bff.yaml] bot list
//	pluma-admin [-f bff.yaml] bot token <username>
//	pluma-admin [-f bff.yaml] bot set <username> [-privacy on|off] [-groups on|off] [-inline <placeholder>] [-inline-geo on|off] [-domain <host>|off] [-main-app <url>|off] [-business on|off]
//	pluma-admin [-f bff.yaml] bot app list <username>
//	pluma-admin [-f bff.yaml] bot app add|edit <username> <short name> [-title <t>] [-url <url>] [-photo <image>] [-description <d>] [-animation <mp4>|off] [-write-access on|off]
//	pluma-admin [-f bff.yaml] bot app rm <username> <short name>
//	pluma-admin [-f bff.yaml] bot attach show|rm <username>
//	pluma-admin [-f bff.yaml] bot attach set <username> [-name <n>] [-url <url>] [-attach-menu on|off] [-side-menu on|off] [-peers <types>] [-write-access on|off] [-settings on|off] [-icon <name>=<file>]... [-no-icon <name>]... [-color <icon>:<color>=#rrggbb|off]...
//	pluma-admin [-f bff.yaml] bot game list <username>
//	pluma-admin [-f bff.yaml] bot game add|edit <username> <short name> [-title <t>] [-photo <image>] [-description <d>] [-animation <mp4>|off]
//	pluma-admin [-f bff.yaml] bot game rm <username> <short name>
//	pluma-admin [-f bff.yaml] bot login show|rm <username>
//	pluma-admin [-f bff.yaml] bot login set|edit <username> [-redirect <url>]... [-origin <origin>|off]...
//	pluma-admin [-f bff.yaml] bot webapp-key
//	pluma-admin [-f bff.yaml] service-photo [image]
//	pluma-admin [-f bff.yaml] inline-bots photos [-replace]
//	pluma-admin [-f bff.yaml] ghost set <@username|user id> on|off
//	pluma-admin [-f bff.yaml] ghost join|leave <@username|user id> <chat>
//	pluma-admin [-f bff.yaml] ghost list <@username|user id>
//	pluma-admin [-f bff.yaml] user verify <@username|user id> on|off
//	pluma-admin langpack fetch -out <dir> [-pack <packs>] [-lang <langs>] [-api-id <id>]
//	pluma-admin [-f bff.yaml] langpack import [-pack <pack>] [-lang <lang>] [-keys] <dir>
//	pluma-admin [-f bff.yaml] langpack list [-pack <pack>]
//	pluma-admin [-f bff.yaml] langpack coverage -pack <pack> -keys <file> [-lang <langs>] [-snapshots <dir>] [-list]
//	pluma-admin [-f bff.yaml] catalog import <dir>
//	pluma-admin models fetch <dir>
//	pluma-admin [-f bff.yaml] models import <dir>
//	pluma-admin [-f bff.yaml] models list
//	pluma-admin [-f bff.yaml] release list|withdraw|restore|mandatory|optional [<platform> <build>]
//	pluma-admin [-f bff.yaml] import-chat accounts|map|plan|run|status|abort ...
//	pluma-admin [-f bff.yaml] calls show <call id>
//	pluma-admin [-f bff.yaml] cdn canary-url [-expired] <dc>
//	pluma-admin [-f bff.yaml] music library-stats
//	pluma-admin [-f bff.yaml] music find <words>
//	pluma-admin [-f bff.yaml] music remove-track <track id>...
//	pluma-admin [-f bff.yaml] music restore-track <track id>...
//	pluma-admin catalog check <dir>
//	pluma-admin catalog receive -dir <dir> [-listen :9099]
//
// login-code generates a fresh code for a pending code request of the phone
// (auth.sendCode or account.sendChangePhoneCode that answered "code sent by
// SMS"), stores only its HMAC in place of the previous code and prints it.
// Anyone who knows the phone can create a request, so when there are several
// it lists them (time, address, checks used) and the administrator picks one
// by its id. Give the code to the user over a channel you trust.
//
// login-unblock clears the login flood counters of a phone (code requests and
// wrong codes; FLOOD_WAIT on every login attempt) or of a client address.
//
// state-raise, state-export-legacy, verify-pts and verify-seq maintain the
// state of users' boxes (user_state, ADR 0011, pp. 10-11, ADR 0020;
// docs/ops/user-state.md). The first two run only while msg and biz are
// stopped: state-raise lifts every user's (or one user's) pts, seq and box
// ids above everything written, after a rollback or a restore from a
// backup; state-export-legacy writes the counters to Redis for a rollback
// to a version before task 002. verify-pts checks that a user's journal has
// no gaps or overlaps, verify-seq that the seq journal has every seq.
//
// outbox shows and repairs the delivery of events (mq_outbox, ADR 0012,
// p. 5): list prints the rows without their content (state pending,
// published, dead or parked); replay returns a user's dead and parked
// events to pending, to be applied in order (after the cause is fixed);
// discard deletes one event for good. replay and discard print who did
// what on stderr.
//
// password reset removes the 2FA password of an account (task 008) and its
// recovery email (task 091) when the owner forgot the password, has no
// recovery email to recover it with and is logged in nowhere to reset it
// with a week's wait (account.resetPassword). Establish who asks outside
// the server first.
//
// bot creates and tunes bot accounts (task 070, ADR 0043): create and token
// print a token, which the server keeps only as a hash, so this is the one
// time it can be read; the token goes to whoever runs the bot, over a
// channel you trust. token replaces the old one. list prints no token. set
// changes the flags of the bot; -privacy off lets it read every message of
// its groups; -domain links it to the site its login buttons go to and
// -main-app gives it a main mini app. app, attach, game and login set up
// the bot platform (task 106, ADR 0068): the direct link mini apps, the
// attachment menu entry, the games and the OpenID Connect client of
// oauth.pluma.chat, whose secret is printed once. Their pictures go through
// dfs and media, so they run in the bff container. webapp-key prints the
// public key third parties check the signature of mini app data with. None
// of them touches a built-in bot (ADR 0062). See docs/ops/bots.md.
//
// service-photo sets the profile photo of the service notifications
// account (777000, "Pluma"), Pluma's by default, the way a client sets its
// own: the account's chats get updateUser. It talks to dfs, media and biz,
// so it runs in the bff container.
//
// inline-bots photos gives the built-in inline bots @gif and @pic (task 099,
// pkg/inlinebots) their photos the same way (task 111). A bot that has a
// photo keeps it, so it is safe to run again; -replace sets the built-in
// photo over the bot's own. See docs/ops/inline-bots.md.
//
// ghost makes an account the support ghost (task 080, ADR 0048): it takes
// part in supergroups and channels without being seen among their members,
// and a mention brings it into a chat. set turns it on or off, its existing
// memberships with it; join and leave take it into a chat nobody called it
// to, named by its link, @name or id; list prints where it is hidden. It
// talks to biz, so it runs in the bff container. See docs/ops/support-ghost.md.
//
// user verify sets or clears the verification badge of an account, the check
// the clients draw next to its name (users.verified). The user service
// changes it and sends updateUser to the account's devices and to the users
// who see it, so it runs in the bff container like service-photo.
//
// langpack maintains the language packs of the clients (task 021, ADR 0025;
// docs/ops/langpacks.md): fetch reads every language of the platform packs
// from Telegram's langpack.* methods, without logging in, into snapshot
// files (<dir>/<pack>/<lang>.json), with the api_id of the owner's
// application from -api-id or $TELEGRAM_API_ID; import puts the files into
// the database with "Telegram" replaced by "Pluma", one new version per
// language that changed, lists what still names Telegram and tells the
// online clients of a changed language (updateLangPackTooLong); list prints
// the stored languages and their versions; coverage compares the keys of a
// built client with the server's strings in each language.
//
// import-chat brings a group of Telegram into Pluma from the export
// Telegram Desktop makes of it, with its files: a new supergroup whose
// messages are those of the Pluma accounts of the same people, dated as
// they were and read by everyone (task 083, ADR 0051). map writes the file
// that tells who is who, for the owner to fill; plan reads the export with
// it and says what would be imported, writing nothing; run imports, and
// goes on where it stopped when run again. It talks to dfs, media and biz,
// so it runs in the bff container with the export mounted. See
// docs/ops/import-chat.md.
//
// calls show prints what the server sees of the end-to-end encryption of a
// group call (task 094, ADR 0060 §5): the height and the emoji
// verification of its chain and, for each participant, whether he is in
// the call, how he polls, the epochs his sound is encrypted with, his
// client's last status report and the alarms he is in. User ids, heights,
// prefixes of hashes and counters only: no phone and no key. See
// docs/ops/group-calls.md.
//
// cdn canary-url prints a URL of the canary of the CDN origin (/c/v1)
// through a delivery of the HTTPS CDN (task 107, ADR 0071), signed as bff
// signs the URLs of files and valid for an hour, with the curl line that
// fetches the 4 KB range bff's health check fetches. It reads the
// deliveries of bff.yaml with bff's checks, so it runs in the bff
// container. -expired prints one whose time has passed instead, which must
// be refused. See docs/ops/cdn.md.
//
// music library-stats measures the libraries of the Music section (task
// 137, ADR 0077 §4), to decide whether to store them: for each user and for
// all together, a track counted once, how many tracks they have, their
// length and estimated size in three qualities, how many tracks were played
// in 30 days and the share of the plays that were of saved tracks. It
// prints no titles. music find lists the tracks of the catalog by words of
// their title, performer and album; music remove-track takes tracks out for
// good at the request of a rights holder: their sound and video leave the
// server and are never fetched again, the tracks stay in the lists greyed
// out; music restore-track undoes it. See docs/ops/music.md.
//
// From the repo root (services run with teamgramd/etc, secrets in .env):
//
//	set -a; . ./.env; set +a; go run ./tools/pluma-admin allowlist add +79991234567 Alice
//
// In Docker: docker compose exec teamgram /app/bin/pluma-admin -f /app/etc2/bff.yaml login-code +79991234567
//
// See docs/ops/security-setup.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/teamgram/marmota/pkg/stores/sqlx"
	"github.com/teamgram/teamgram-server/pkg/conf"
	"github.com/teamgram/teamgram-server/pkg/logincode"
	"github.com/teamgram/teamgram-server/pkg/phoneallowlist"
	"github.com/teamgram/teamgram-server/pkg/phonenumber"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/kv"
)

// config is the part of the bff config the tool needs.
type config struct {
	Mysql     sqlx.Config
	KV        kv.KvConf
	LoginCode logincode.Config
}

// allowlist is what the tool changes in the phone allowlist.
type allowlist interface {
	logincode.Allowlist
	Add(ctx context.Context, phone, note string) (bool, error)
	Remove(ctx context.Context, phone string) (bool, error)
	List(ctx context.Context) ([]phoneallowlist.Entry, error)
}

// codeIssuer issues login codes for pending requests and clears flood limits.
type codeIssuer interface {
	Pending(ctx context.Context, phone string) ([]logincode.PendingRequest, error)
	Reissue(ctx context.Context, phone, requestId string) (*logincode.Reissued, error)
	Unblock(ctx context.Context, phone string) error
	UnblockIP(ctx context.Context, ip string) error
}

// backend connects to the stores named by the config file.
type backend func(configFile string) (allowlist, codeIssuer, error)

func main() {
	logx.Disable()
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, connect))
}

func connect(configFile string) (allowlist, codeIssuer, error) {
	var c config
	if err := conf.Load(configFile, &c); err != nil {
		return nil, nil, fmt.Errorf("config %s: %w", configFile, err)
	}
	list := phoneallowlist.New(sqlx.NewMySQL(&c.Mysql))
	codes, err := logincode.NewService(c.LoginCode, list, kv.NewStore(c.KV))
	if err != nil {
		return nil, nil, err
	}
	return list, codes, nil
}

const usage = `Usage:
  pluma-admin [-f bff.yaml] allowlist add <phone> [note...]
  pluma-admin [-f bff.yaml] allowlist remove <phone>
  pluma-admin [-f bff.yaml] allowlist list
  pluma-admin [-f bff.yaml] login-code <phone> [request-id]
  pluma-admin [-f bff.yaml] login-unblock <phone|ip>
  pluma-admin [-f bff.yaml] state-raise -by <margin> [-user <id>]
  pluma-admin [-f bff.yaml] state-export-legacy -margin <margin>
  pluma-admin [-f bff.yaml] verify-pts [-after <pts>] <user id>
  pluma-admin [-f bff.yaml] verify-seq [-after <seq>] <user id>
  pluma-admin [-f bff.yaml] outbox list [-state pending|published|dead|parked] [-user <id>] [-limit <n>]
  pluma-admin [-f bff.yaml] outbox replay -user <id>
  pluma-admin [-f bff.yaml] outbox discard -id <event id>
  pluma-admin [-f bff.yaml] migrate up [-dir <sql dir>] [-wait <duration>]
  pluma-admin [-f bff.yaml] migrate status [-dir <sql dir>]
  pluma-admin [-f bff.yaml] migrate baseline -through <file> [-dir <sql dir>]
  pluma-admin [-f bff.yaml] moderation reports [-all]
  pluma-admin [-f bff.yaml] moderation restrict|ban <phone> [-days <n>]   (emergency access; the panel is the normal way)
  pluma-admin [-f bff.yaml] moderation lift <phone>
  pluma-admin [-f bff.yaml] moderation block-channel|unblock-channel|block-chat|unblock-chat <id>
  pluma-admin [-f bff.yaml] registration open|list   (who may sign up: every number or the allowlist)
  pluma-admin [-f bff.yaml] panel owner <login>   (the first owner of the moderation panel)
  pluma-admin [-f bff.yaml] panel reset-passkey <login>
  pluma-admin [-f bff.yaml] password reset <phone>   (removes the 2FA password and its recovery email)
  pluma-admin [-f bff.yaml] bot create <username> <name...> [-owner <phone>]   (prints the token)
  pluma-admin [-f bff.yaml] bot list
  pluma-admin [-f bff.yaml] bot token <username>   (replaces the token)
  pluma-admin [-f bff.yaml] bot set <username> [-privacy on|off] [-groups on|off] [-inline <placeholder>] [-inline-geo on|off] [-domain <host>|off] [-main-app <url>|off] [-business on|off]
  pluma-admin [-f bff.yaml] bot app list <username>   (direct link mini apps, docs/ops/bots.md)
  pluma-admin [-f bff.yaml] bot app add|edit <username> <short name> [-title <t>] [-url <url>] [-photo <image>] [-description <d>] [-animation <mp4>|off] [-write-access on|off]
  pluma-admin [-f bff.yaml] bot app rm <username> <short name>
  pluma-admin [-f bff.yaml] bot attach show|rm <username>   (the attachment menu entry)
  pluma-admin [-f bff.yaml] bot attach set <username> [-name <n>] [-url <url>] [-attach-menu on|off] [-side-menu on|off] [-peers all|same_bot,bot,pm,chat,broadcast] [-write-access on|off] [-settings on|off] [-icon <name>=<svg|tgs>]... [-no-icon <name>]... [-color <icon>:<color>=#rrggbb|off]...
  pluma-admin [-f bff.yaml] bot game list <username>
  pluma-admin [-f bff.yaml] bot game add|edit <username> <short name> [-title <t>] [-photo <image>] [-description <d>] [-animation <mp4>|off]
  pluma-admin [-f bff.yaml] bot game rm <username> <short name>
  pluma-admin [-f bff.yaml] bot login show|rm <username>   (the OpenID Connect client of oauth.pluma.chat)
  pluma-admin [-f bff.yaml] bot login set <username> -redirect <url>... [-origin <origin>]...   (prints the client secret once)
  pluma-admin [-f bff.yaml] bot login edit <username> [-redirect <url>]... [-origin <origin>|off]...   (keeps the secret)
  pluma-admin [-f bff.yaml] bot webapp-key   (the public key of the signature of mini app data)
  pluma-admin [-f bff.yaml] service-photo [image]   (the service account's photo; Pluma's by default)
  pluma-admin [-f bff.yaml] inline-bots photos [-replace]   (the photos of @gif and @pic; a bot with a photo keeps it without -replace)
  pluma-admin [-f bff.yaml] ghost set <@username|user id> on|off   (the support ghost: in chats, unseen)
  pluma-admin [-f bff.yaml] ghost join|leave <@username|user id> <t.me link|@name|chat id>
  pluma-admin [-f bff.yaml] ghost list <@username|user id>
  pluma-admin [-f bff.yaml] user verify <@username|user id> on|off   (the verification badge)
  pluma-admin langpack fetch -out <dir> [-pack android,ios,...] [-lang ru,...] [-api-id <id>]   (from Telegram; $TELEGRAM_API_ID)
  pluma-admin [-f bff.yaml] langpack import [-pack <pack>] [-lang <lang>] [-keys] <dir>
  pluma-admin [-f bff.yaml] langpack list [-pack <pack>]
  pluma-admin [-f bff.yaml] langpack coverage -pack <pack> -keys <file> [-lang ru,...] [-snapshots <dir>] [-list]
  pluma-admin [-f bff.yaml] catalog import <dir>   (a collection of the catalog from Telegram, task 024)
  pluma-admin models fetch <dir>                   (the models the clients recognise speech with, task 121)
  pluma-admin [-f bff.yaml] models import <dir>
  pluma-admin [-f bff.yaml] models list
  pluma-admin [-f bff.yaml] release list           (the current release of each client app, task 054)
  pluma-admin [-f bff.yaml] release withdraw|restore <platform> <build>   (roll a release back, or forward again)
  pluma-admin [-f bff.yaml] release mandatory|optional android|ios <build>   (the apps offer the release without "Skip", or with it again)
  pluma-admin [-f bff.yaml] import-chat accounts   (the Pluma accounts and their ids)
  pluma-admin [-f bff.yaml] import-chat map -dir <export> [-out <mapping.json>]   (who of a Telegram export is who in Pluma, to fill)
  pluma-admin [-f bff.yaml] import-chat plan -dir <export> [-mapping <file>] [-missing-media=skip]   (what would be imported; writes nothing)
  pluma-admin [-f bff.yaml] import-chat run -dir <export> [-mapping <file>] [-missing-media=skip] (-storage-dir <dir> | -free-bytes <n>) [-batch <n>] [-pause <d>] [-title <t>]
  pluma-admin [-f bff.yaml] import-chat status [-dir <export> | <import id>]
  pluma-admin [-f bff.yaml] import-chat abort <import id>   (drops an import that is not finished)
  pluma-admin [-f bff.yaml] calls show <call id>   (the encryption of a group call: chain, polls, epochs, reports, alarms)
  pluma-admin [-f bff.yaml] cdn canary-url [-expired] <dc>   (a signed URL of the CDN canary for an hour, and the curl that checks it)
  pluma-admin [-f bff.yaml] music library-stats   (how much music the users saved and what they play of it)
  pluma-admin [-f bff.yaml] music find <words>   (tracks of the catalog and their ids)
  pluma-admin [-f bff.yaml] music remove-track|restore-track <track id>...   (their sound and video are never fetched again, or are)
  pluma-admin catalog check <dir>   (decodes a collection, stores nothing)
  pluma-admin catalog receive -dir <dir> [-listen :9099]   (takes a collection; $CATALOG_UPLOAD_TOKEN)
  pluma-admin -f dfs.yaml storage init [-admin <url>] [-wait <duration>]   (GARAGE_ADMIN_TOKEN)
  pluma-admin -f push.yaml push check   (asks APNs and FCM whether they take the keys; nothing is delivered)

Phones are international numbers, e.g. +79991234567.
state-raise and state-export-legacy run only while msg and biz are stopped.
`

var errUsage = errors.New("usage")

// run executes the command in args and returns the exit code: 0 success,
// 1 failure, 2 bad usage.
func run(args []string, stdout, stderr io.Writer, connect backend) int {
	flags := flag.NewFlagSet("pluma-admin", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, usage)
		fmt.Fprintln(stderr, "\nFlags:")
		flags.PrintDefaults()
	}
	configFile := flags.String("f", "teamgramd/etc/bff.yaml", "bff config file (secrets come from the environment, see .env)")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	err := dispatch(flags.Args(), *configFile, stdout, connect)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage):
		flags.Usage()
		return 2
	default:
		fmt.Fprintln(stderr, "pluma-admin:", err)
		return 1
	}
}

func dispatch(args []string, configFile string, stdout io.Writer, connect backend) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "state-raise", "state-export-legacy", "verify-pts", "verify-seq":
		return boxCommand(args, configFile, stdout)
	case "outbox":
		return outboxCommand(args, configFile, stdout)
	case "migrate":
		return migrateCommand(args, configFile, stdout)
	case "storage":
		return storageCommand(args, configFile, stdout)
	case "bot":
		return botCommand(args, configFile, stdout)
	case "moderation":
		return moderationCommand(args, configFile, stdout)
	case "panel":
		return panelCommand(args, configFile, stdout)
	case "password":
		return passwordCommand(args, configFile, stdout)
	case "push":
		return pushCommand(args, configFile, stdout)
	case "service-photo":
		return servicePhotoCommand(args, configFile, stdout)
	case "inline-bots":
		return inlineBotsCommand(args, configFile, stdout)
	case "ghost":
		return ghostCommand(args, configFile, stdout)
	case "user":
		return userCommand(args, configFile, stdout)
	case "langpack":
		return langpackCommand(args, configFile, stdout)
	case "catalog":
		return catalogCommand(args, configFile, stdout)
	case "models":
		return modelsCommand(args, configFile, stdout)
	case "release":
		return releaseCommand(args, configFile, stdout)
	case "registration":
		return registrationCommand(args, configFile, stdout)
	case "import-chat":
		return importChatCommand(args, configFile, stdout)
	case "calls":
		return callsCommand(args, configFile, stdout)
	case "cdn":
		return cdnCommand(args, configFile, stdout, time.Now())
	case "music":
		return musicCommand(args, configFile, stdout)
	}
	var cmd func(ctx context.Context, list allowlist, codes codeIssuer) error
	switch {
	case args[0] == "allowlist" && len(args) >= 3 && args[1] == "add":
		phone, err := normalize(args[2])
		if err != nil {
			return err
		}
		note := strings.Join(args[3:], " ")
		cmd = func(ctx context.Context, list allowlist, _ codeIssuer) error {
			added, err := list.Add(ctx, phone, note)
			if err != nil {
				return err
			}
			if added {
				fmt.Fprintf(stdout, "+%s added to the allowlist.\n", phone)
			} else {
				fmt.Fprintf(stdout, "+%s is already on the allowlist.\n", phone)
			}
			return nil
		}
	case args[0] == "allowlist" && len(args) == 3 && args[1] == "remove":
		phone, err := normalize(args[2])
		if err != nil {
			return err
		}
		cmd = func(ctx context.Context, list allowlist, _ codeIssuer) error {
			removed, err := list.Remove(ctx, phone)
			if err != nil {
				return err
			}
			if !removed {
				return fmt.Errorf("+%s is not on the allowlist", phone)
			}
			fmt.Fprintf(stdout, "+%s removed from the allowlist. Its existing sessions stay active: end them in the app (Settings > Devices) if needed.\n", phone)
			return nil
		}
	case args[0] == "allowlist" && len(args) == 2 && args[1] == "list":
		cmd = func(ctx context.Context, list allowlist, _ codeIssuer) error {
			entries, err := list.List(ctx)
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "PHONE\tADDED\tNOTE")
			for _, e := range entries {
				fmt.Fprintf(w, "+%s\t%s\t%s\n", e.Phone, time.Unix(e.CreatedAt, 0).Format("2006-01-02 15:04"), e.Note)
			}
			if err = w.Flush(); err != nil {
				return err
			}
			fmt.Fprintf(stdout, "%d phone(s).\n", len(entries))
			return nil
		}
	case args[0] == "login-code" && (len(args) == 2 || len(args) == 3):
		phone, err := normalize(args[1])
		if err != nil {
			return err
		}
		var requestId string
		if len(args) == 3 {
			requestId = args[2]
		}
		cmd = func(ctx context.Context, _ allowlist, codes codeIssuer) error {
			return loginCode(ctx, stdout, codes, phone, requestId)
		}
	case args[0] == "login-unblock" && len(args) == 2:
		if ip, err := netip.ParseAddr(strings.TrimSpace(args[1])); err == nil {
			cmd = func(ctx context.Context, _ allowlist, codes codeIssuer) error {
				if err := codes.UnblockIP(ctx, ip.String()); err != nil {
					return err
				}
				fmt.Fprintf(stdout, "Login limits of %s cleared (an IPv6 address clears its /64).\n", ip)
				return nil
			}
			break
		}
		phone, err := normalize(args[1])
		if err != nil {
			return err
		}
		cmd = func(ctx context.Context, _ allowlist, codes codeIssuer) error {
			if err := codes.Unblock(ctx, phone); err != nil {
				return err
			}
			fmt.Fprintf(stdout, "Login limits of +%s cleared: code requests and wrong codes count from zero.\n", phone)
			return nil
		}
	default:
		return errUsage
	}

	list, codes, err := connect(configFile)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return cmd(ctx, list, codes)
}

// loginCode issues a code for the chosen pending request of phone, or lists
// the requests when the choice is not clear.
func loginCode(ctx context.Context, stdout io.Writer, codes codeIssuer, phone, requestId string) error {
	r, err := codes.Reissue(ctx, phone, requestId)
	if errors.Is(err, logincode.ErrAmbiguousRequest) || (requestId != "" && errors.Is(err, logincode.ErrNoPendingRequest)) {
		list, listErr := codes.Pending(ctx, phone)
		if listErr != nil {
			return listErr
		}
		if len(list) > 0 {
			fmt.Fprintf(stdout, "Pending login code requests for +%s:\n", phone)
			printRequests(stdout, list)
			fmt.Fprintf(stdout, "Anyone who knows the phone can make a request: ask the owner when and from where they asked, then run: login-code +%s <ID>\n", phone)
		}
		return err
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Login code for +%s: %s\n", phone, r.Code)
	fmt.Fprintf(stdout, "Valid until %s. Request %s made at %s from %s; checks used: %d of %d.\n",
		r.ExpiresAt.Format("15:04:05 MST"),
		r.Id,
		r.RequestedAt.Format("2006-01-02 15:04:05 MST"),
		orUnknown(r.ClientIp),
		r.Attempts, logincode.MaxAttempts)
	fmt.Fprintln(stdout, "Give it only to the owner of the phone, over a channel you trust. It is not stored and cannot be shown again.")
	return nil
}

func printRequests(stdout io.Writer, list []logincode.PendingRequest) {
	w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tREQUESTED\tFROM\tCHECKS USED\tCODE ISSUED\tENDS")
	for _, r := range list {
		issued := "no"
		if r.HasCode {
			issued = "yes"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%d of %d\t%s\t%s\n", r.Id,
			r.RequestedAt.Format("2006-01-02 15:04:05 MST"), orUnknown(r.ClientIp),
			r.Attempts, logincode.MaxAttempts, issued, r.EndsAt.Format("15:04:05 MST"))
	}
	_ = w.Flush()
}

// normalize turns a phone as typed by the administrator into the stored form
// (digits without '+'), the same way the server normalizes client input.
func normalize(phone string) (string, error) {
	_, digits, err := phonenumber.CheckPhoneNumberInvalid(strings.TrimSpace(phone))
	if err != nil {
		return "", fmt.Errorf("invalid phone number %q: use the international format, e.g. +79991234567", phone)
	}
	return digits, nil
}

func orUnknown(s string) string {
	if s == "" {
		return "an unknown address"
	}
	return s
}
