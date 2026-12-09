package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/schema"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/server"
	"github.com/mschultheis/ezdash/internal/version"
)

const usage = `usage:
  ezdash                 serve the dashboard
  ezdash version         print the version
  ezdash hash-password   read a password (one line) from stdin, print its bcrypt hash
  ezdash schema -out DIR write the JSON schema files of the config into DIR
  ezdash check [-config DIR] [-allow-missing-secrets | -probe]
                         load and validate the config, print a summary;
                         -probe also runs every tile's queries once and
                         prints each login, request and value step
`

// runSubcommand runs the command named by args[0] and returns the exit code.
func runSubcommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	switch {
	case args[0] == "version" && len(args) == 1:
		fmt.Fprintln(stdout, "ezdash", version.String())
		return 0
	case args[0] == "hash-password" && len(args) == 1:
		return hashPassword(stdin, stdout, stderr)
	case args[0] == "check":
		return checkConfig(args[1:], stdout, stderr)
	case args[0] == "schema":
		return writeSchemas(args[1:], stderr)
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
}

// hashPassword prints the bcrypt hash of the first line of stdin. The
// password is never echoed.
func hashPassword(stdin io.Reader, stdout, stderr io.Writer) int {
	line, err := bufio.NewReader(io.LimitReader(stdin, 4096)).ReadString('\n')
	if err != nil && err != io.EOF {
		fmt.Fprintln(stderr, "hash-password: reading stdin failed")
		return 1
	}
	pw := strings.TrimRight(line, "\r\n")
	switch {
	case pw == "":
		fmt.Fprintln(stderr, "hash-password: empty password")
		return 1
	case len(pw) > 72:
		fmt.Fprintln(stderr, "hash-password: password longer than 72 bytes")
		return 1
	}
	h, err := auth.HashPassword(pw)
	if err != nil {
		fmt.Fprintln(stderr, "hash-password: hashing failed")
		return 1
	}
	fmt.Fprintln(stdout, h)
	return 0
}

// authSettingsTTL bounds how long settings read directly from ezdash.yaml
// (degraded mode) are reused.
const authSettingsTTL = 2 * time.Second

// authSettings returns the settings function for auth.New: the auth section
// of the valid config in store, or, while the store has none (degraded
// start), ezdash.yaml loaded on its own and cached for authSettingsTTL.
func authSettings(store server.ConfigSource, dir string, r secrets.Resolver, now func() time.Time) func() (*config.AuthConfig, error) {
	var (
		mu      sync.Mutex
		fetched time.Time
		cached  *config.AuthConfig
		cerr    error
	)
	return func() (*config.AuthConfig, error) {
		if c, _ := store.Current(); c != nil {
			return &c.Settings.Auth, nil
		}
		mu.Lock()
		defer mu.Unlock()
		t := now()
		if fetched.IsZero() || t.Sub(fetched) > authSettingsTTL || t.Before(fetched) {
			st, err := config.LoadSettings(dir, r)
			cached, cerr, fetched = &st.Auth, err, t
			if err != nil {
				cached = nil
			}
		}
		return cached, cerr
	}
}

// writeSchemas implements "schema -out DIR".
func writeSchemas(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("schema", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("out", "", "directory to write the schema files to")
	if err := fs.Parse(args); err != nil || *out == "" || fs.NArg() != 0 {
		if err == nil {
			fmt.Fprint(stderr, usage)
		}
		return 2
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintln(stderr, "schema:", err)
		return 1
	}
	for _, n := range schema.Names() {
		b, ok := schema.FileJSON(n)
		if !ok {
			fmt.Fprintln(stderr, "schema: cannot render", n)
			return 1
		}
		if err := os.WriteFile(filepath.Join(*out, n+".schema.json"), b, 0o644); err != nil {
			fmt.Fprintln(stderr, "schema:", err)
			return 1
		}
	}
	return 0
}
