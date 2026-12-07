package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/server"
)

const usage = `usage:
  ezdash                 serve the dashboard
  ezdash hash-password   read a password (one line) from stdin, print its bcrypt hash
`

// runSubcommand runs the command named by args[0] and returns the exit code.
func runSubcommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	switch {
	case args[0] == "hash-password" && len(args) == 1:
		return hashPassword(stdin, stdout, stderr)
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
