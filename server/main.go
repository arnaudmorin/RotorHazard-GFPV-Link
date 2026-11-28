// gfpvlink: the GFPV Link server (API + web app) and its admin commands.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gfpvlink/internal/api"
	"gfpvlink/internal/site"
)

const usage = `Usage: gfpvlink <command>

  serve                          run the server (default)
  event create "<name>" [YYYY-MM-DD]
  event list
  event rotate-token <slug>
  event status <slug> live|locked|archived
  admin-password                 read a password on stdin, print its bcrypt hash
  healthcheck                    exit 0 when the local server answers

Environment:
  GFPV_LISTEN               address to listen on (default :8080)
  GFPV_DB                   SQLite file (default gfpvlink.sqlite)
  GFPV_ADMIN_PASSWORD       password of the web admin (/admin); empty = admin off
  GFPV_ADMIN_PASSWORD_HASH  bcrypt hash instead of the clear password (see admin-password)
`

func main() {
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve()
	case "event":
		err = event(args)
	case "admin-password":
		err = adminPassword()
	case "healthcheck":
		err = healthcheck()
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gfpvlink:", err)
		os.Exit(1)
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func openStore() (*api.Store, error) {
	return api.Open(env("GFPV_DB", "gfpvlink.sqlite"))
}

func serve() error {
	store, err := openStore()
	if err != nil {
		return err
	}
	defer store.Close()

	logger := log.New(os.Stdout, "", log.LstdFlags|log.LUTC)
	cfg := api.Config{
		BadTokenDelay:     time.Second,
		AdminPassword:     os.Getenv("GFPV_ADMIN_PASSWORD"),
		AdminPasswordHash: os.Getenv("GFPV_ADMIN_PASSWORD_HASH"),
		Log:               logger,
	}
	if cfg.AdminPassword == "" && cfg.AdminPasswordHash == "" {
		logger.Print("WARN admin is off: set GFPV_ADMIN_PASSWORD to create race days from /admin")
	}

	srv := &http.Server{
		Addr:              env("GFPV_LISTEN", ":8080"),
		Handler:           site.Handler(api.New(store, cfg), site.App()),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	logger.Printf("INFO GFPV Link %s listening on %s, database %s", api.Version, srv.Addr, env("GFPV_DB", "gfpvlink.sqlite"))
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func event(args []string) error {
	if len(args) == 0 {
		return errors.New("event: create, list, rotate-token or status")
	}
	store, err := openStore()
	if err != nil {
		return err
	}
	defer store.Close()

	switch sub := args[0]; {
	case sub == "create" && (len(args) == 2 || len(args) == 3):
		name := strings.TrimSpace(args[1])
		var date *string
		if len(args) == 3 {
			if _, err := time.Parse("2006-01-02", args[2]); err != nil {
				return errors.New("date: YYYY-MM-DD")
			}
			date = &args[2]
		}
		if name == "" {
			return errors.New(`usage: event create "<name>" [YYYY-MM-DD]`)
		}
		c, err := store.Create(name, date)
		if err != nil {
			return err
		}
		fmt.Printf("Event created.\n  Event ID (slug): %s\n  Push token:      %s\n", c.Slug, c.Token)
		fmt.Println("Put both in RotorHazard > Settings > GFPV Link. The token is not shown again.")
	case sub == "list" && len(args) == 1:
		list, err := store.ListAll()
		if err != nil {
			return err
		}
		for _, e := range list {
			fmt.Printf("%-40s %-9s %s\n", e.Slug, e.Status, e.Name)
		}
	case sub == "rotate-token" && len(args) == 2:
		token, err := store.RotateToken(args[1])
		if err != nil {
			return err
		}
		if token == "" {
			return errors.New("unknown event")
		}
		fmt.Println("New push token:", token)
	case sub == "status" && len(args) == 3:
		ok, err := store.SetStatus(args[1], args[2])
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("unknown event")
		}
		fmt.Println("OK")
	default:
		return errors.New("event: create, list, rotate-token or status (see gfpvlink help)")
	}
	return nil
}

func adminPassword() error {
	fmt.Fprint(os.Stderr, "Admin password: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return err
	}
	pw := strings.TrimRight(line, "\r\n")
	if len(pw) < 8 {
		return errors.New("use at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr)
	fmt.Println(string(hash))
	return nil
}

func healthcheck() error {
	_, port, err := net.SplitHostPort(env("GFPV_LISTEN", ":8080"))
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + port + "/api/v2/health")
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("health: HTTP %d", res.StatusCode)
	}
	return nil
}
