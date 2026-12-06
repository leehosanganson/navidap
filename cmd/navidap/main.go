package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"unicode"

	"github.com/leehosanganson/navidap/internal/config"
	"github.com/leehosanganson/navidap/internal/subsonic"
	"github.com/leehosanganson/navidap/internal/syncer"
	"github.com/leehosanganson/navidap/internal/tui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "navidap:", terminalText(err.Error()))
		os.Exit(1)
	}
}
func terminalText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
func run(ctx context.Context, args []string, out io.Writer) error {
	cliSync := len(args) > 0 && args[0] == "sync"
	if cliSync {
		args = args[1:]
	}
	flags := flag.NewFlagSet("navidap", flag.ContinueOnError)
	flags.SetOutput(out)
	configPath := flags.String("config", "", "config file (default: user config directory/navidap/config.json)")
	initConfig := flags.Bool("init", false, "create a private starter config without overwriting an existing file")
	server := flags.String("server", "", "Navidrome URL (overrides NAVIDROME_URL and config)")
	user := flags.String("username", "", "Navidrome username (overrides NAVIDROME_USERNAME and config)")
	dest := flags.String("dest", "", "existing dedicated folder on the mounted SD card")
	playlist := flags.String("playlist", "", "exact playlist name (default DAP)")
	id := flags.String("playlist-id", "", "playlist ID, if names are ambiguous")
	format := flags.String("filename-format", "", "filename template, default {song_name}; extension added automatically")
	apply := flags.Bool("apply", false, "apply all changes without TUI; default is preview")
	empty := flags.Bool("allow-empty", false, "allow an empty playlist to remove every managed song")
	flags.Usage = func() {
		fmt.Fprintln(out, "Usage: navidap [options]                  Open the interactive TUI\n       navidap --init [--config path]      Create a private starter config\n       navidap sync [options] [--apply]    Preview or apply changes without TUI\n\nCLI sync previews by default. Credentials: config or NAVIDROME_USERNAME / NAVIDROME_PASSWORD.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if *apply && !cliSync {
		return fmt.Errorf("--apply requires navidap sync; the default TUI asks for confirmation")
	}
	if *initConfig && cliSync {
		return fmt.Errorf("use navidap --init, not navidap sync --init")
	}
	explicit := *configPath != ""
	if !explicit {
		var err error
		*configPath, err = config.DefaultPath()
		if err != nil {
			return err
		}
	}
	if *initConfig {
		if err := config.Init(*configPath); err != nil {
			return err
		}
		fmt.Fprintf(out, "Created %s. Edit username and destination; set password in config or NAVIDROME_PASSWORD.\n", terminalText(*configPath))
		return nil
	}
	cfg, err := config.Load(*configPath, explicit)
	if err != nil {
		return err
	}
	for name, target := range map[string]*string{"NAVIDROME_URL": &cfg.Server, "NAVIDROME_USERNAME": &cfg.Username, "NAVIDROME_PASSWORD": &cfg.Password, "NAVIDAP_DEST": &cfg.Destination, "NAVIDAP_FILENAME_FORMAT": &cfg.FilenameFormat} {
		if value, ok := os.LookupEnv(name); ok {
			*target = value
		}
	}
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "server":
			cfg.Server = *server
		case "username":
			cfg.Username = *user
		case "dest":
			cfg.Destination = *dest
		case "playlist":
			cfg.Playlist = *playlist
			cfg.PlaylistID = ""
		case "playlist-id":
			cfg.PlaylistID = *id
		case "filename-format":
			cfg.FilenameFormat = *format
		}
	})
	// An explicit ID wins over an explicit name regardless of flag iteration order.
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "playlist-id" {
			cfg.PlaylistID = *id
		}
	})
	if !cliSync {
		var client *subsonic.Client
		var source string
		return tui.Run(ctx, tui.Session{
			Destination: cfg.Destination, Format: cfg.FilenameFormat,
			SetDestination: func(dest string) error { cfg.Destination = dest; return nil },
			Load: func(ctx context.Context) ([]syncer.Track, error) {
				if cfg.Destination == "" {
					return nil, fmt.Errorf("set destination in config or pass --dest; the folder must already exist")
				}
				if e := syncer.ValidateFormat(cfg.FilenameFormat); e != nil {
					return nil, e
				}
				var e error
				client, e = subsonic.New(cfg.Server, cfg.Username, cfg.Password)
				if e != nil {
					return nil, e
				}
				p, e := client.Playlist(ctx, cfg.Playlist, cfg.PlaylistID)
				if e != nil {
					return nil, e
				}
				source = client.Source(p.ID)
				return p.Tracks, nil
			},
			Preview: func(ctx context.Context, tracks []syncer.Track) (syncer.Plan, error) {
				return syncer.Sync(ctx, cfg.Destination, source, tracks, client, syncer.Options{AllowEmpty: *empty, FilenameFormat: cfg.FilenameFormat})
			},
			Apply: func(ctx context.Context, tracks []syncer.Track, plan syncer.Plan, selection map[string]bool) error {
				_, e := syncer.Sync(ctx, cfg.Destination, source, tracks, client, syncer.Options{Apply: true, AllowEmpty: *empty, FilenameFormat: cfg.FilenameFormat, Selection: selection, ExpectedPlan: plan.Fingerprint()})
				return e
			},
		}, os.Stdin, out)
	}
	if cfg.Destination == "" {
		return fmt.Errorf("set destination in config or pass --dest; the folder must already exist")
	}
	if err = syncer.ValidateFormat(cfg.FilenameFormat); err != nil {
		return err
	}
	client, err := subsonic.New(cfg.Server, cfg.Username, cfg.Password)
	if err != nil {
		return err
	}
	p, err := client.Playlist(ctx, cfg.Playlist, cfg.PlaylistID)
	if err != nil {
		return err
	}
	opts := syncer.Options{Apply: *apply, AllowEmpty: *empty, FilenameFormat: cfg.FilenameFormat}
	plan, err := syncer.Sync(ctx, cfg.Destination, client.Source(p.ID), p.Tracks, client, opts)
	if err != nil {
		return err
	}
	mode := "Preview"
	if opts.Apply {
		mode = "Completed"
	}
	fmt.Fprintf(out, "%s: %s\nAdd: %d  Remove: %d  Keep: %d  Rename: %d\n", mode, terminalText(p.Name), len(plan.Add), len(plan.Remove), plan.Keep, len(plan.Rename))
	for _, t := range plan.Add {
		fmt.Fprintf(out, "+ %s -> %s\n", terminalText(t.Title), terminalText(plan.Paths[t.ID]))
	}
	for _, path := range plan.Remove {
		fmt.Fprintf(out, "- %s\n", terminalText(path))
	}
	for _, r := range plan.Rename {
		fmt.Fprintf(out, "~ %s -> %s\n", terminalText(r.From), terminalText(r.To))
	}
	if !opts.Apply {
		fmt.Fprintln(out, "No files changed. Run navidap sync --apply with the same options, or open navidap for interactive selection.")
	}
	return nil
}
