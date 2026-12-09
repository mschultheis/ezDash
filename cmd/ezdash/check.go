package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/probe"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/registry"
	"github.com/mschultheis/ezdash/internal/theme"
)

// checkPlaceholder stands in for unset EZDASH_SECRET_* variables under
// -allow-missing-secrets. It is never printed.
const checkPlaceholder = "ezdash-check-placeholder"

// checkConfig implements "check [-config DIR] [-allow-missing-secrets]": it
// loads the config with the real loader, then resolves every secret reference
// in it (values are discarded, never printed).
func checkConfig(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("config", env("EZDASH_CONFIG_DIR", "/config"), "config directory to check")
	allowMissing := fs.Bool("allow-missing-secrets", false, "treat unset EZDASH_SECRET_* variables as set to a placeholder")
	doProbe := fs.Bool("probe", false, "after the check, run every tile's queries once and print each step")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		if err == nil {
			fmt.Fprint(stderr, usage)
		}
		return 2
	}
	if *doProbe && *allowMissing {
		// Placeholders would be sent to the services as credentials.
		fmt.Fprintln(stderr, "check: -probe needs the real secrets; it cannot be combined with -allow-missing-secrets")
		return 2
	}
	r := secrets.FromEnv()
	if *allowMissing {
		lookup := r.Env
		r.Env = func(name string) (string, bool) {
			if v, ok := lookup(name); ok {
				return v, true
			}
			if strings.HasPrefix(name, "EZDASH_SECRET_") {
				return checkPlaceholder, true
			}
			return "", false
		}
	}
	c, err := config.LoadWith(*dir, r)
	if err == nil {
		err = checkSecrets(c, r)
	}
	if err == nil {
		err = checkThemes(c, *dir)
	}
	if err != nil {
		fmt.Fprintln(stderr, "check:", err)
		return 1
	}
	tiles := 0
	for _, p := range c.Pages {
		for _, g := range p.Groups {
			tiles += len(g.Tiles)
		}
	}
	fmt.Fprintf(stdout, "ok: %d pages, %d tiles, %d sources\n", len(c.Pages), tiles, len(c.Sources))
	if *doProbe && !probeAll(c, r, stdout) {
		return 1
	}
	return 0
}

// checkSecrets resolves the secret references of settings (auth) and of
// every source, in name order. Tile fields never carry secrets.
func checkSecrets(c *config.Config, r secrets.Resolver) error {
	if err := expandAll(reflect.ValueOf(c.Settings), r); err != nil {
		return fmt.Errorf("ezdash.yaml: %w", err)
	}
	for _, name := range slices.Sorted(maps.Keys(c.Sources)) {
		if err := expandAll(reflect.ValueOf(c.Sources[name]), r); err != nil {
			return fmt.Errorf("sources.%s: %w", name, err)
		}
	}
	return nil
}

// checkThemes loads the configured themes the way the server does, so an
// unknown name or a broken theme file fails the check instead of silently
// falling back to graphite at runtime.
func checkThemes(c *config.Config, dir string) error {
	keys := []struct{ key, name string }{{"theme", c.Settings.Theme}}
	if c.Settings.ThemeLight != "" {
		keys = []struct{ key, name string }{{"theme.dark", c.Settings.Theme}, {"theme.light", c.Settings.ThemeLight}}
	}
	for _, k := range keys {
		if k.name == "" {
			continue
		}
		if _, err := theme.Load(k.name, dir); err != nil {
			return fmt.Errorf("ezdash.yaml: %s: %w", k.key, err)
		}
	}
	return nil
}

// expandAll resolves every string in v that contains a secret reference. The
// loader keeps references unexpanded and only checks their syntax, so this
// is where a missing variable or file shows up. Errors name the reference only.
func expandAll(v reflect.Value, r secrets.Resolver) error {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return expandAll(v.Elem(), r)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				if err := expandAll(v.Field(i), r); err != nil {
					return err
				}
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			if err := expandAll(v.Index(i), r); err != nil {
				return err
			}
		}
	case reflect.Map:
		for it := v.MapRange(); it.Next(); {
			if err := expandAll(it.Value(), r); err != nil {
				return err
			}
		}
	case reflect.String:
		if s := v.String(); strings.Contains(s, "${") {
			if _, err := r.Expand(s); err != nil {
				return err
			}
		}
	}
	return nil
}

// probeParallel is how many tiles are probed at the same time.
const probeParallel = 8

// probeAll probes every tile with queries (in parallel, printed in
// dashboard order) and prints one block per tile. It returns false if any
// step failed.
func probeAll(c *config.Config, r secrets.Resolver, stdout io.Writer) bool {
	var tiles []config.Tile
	for _, p := range c.Pages {
		for _, g := range p.Groups {
			for _, t := range g.Tiles {
				if probe.HasQueries(t) {
					tiles = append(tiles, t)
				}
			}
		}
	}
	build := func(sc config.SourceConfig) (source.Instant, error) { return registry.New(sc, r) }
	blocks := make([]string, len(tiles))
	oks := make([]bool, len(tiles))
	sem := make(chan struct{}, probeParallel)
	var wg sync.WaitGroup
	for i, t := range tiles {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			var b strings.Builder
			tr, err := probe.Tile(context.Background(), c, t.ID, build)
			oks[i] = err == nil && printSteps(&b, t, tr.Snapshot())
			if err != nil {
				fmt.Fprintf(&b, "tile %s\n  error: %s\n", t.ID, secrets.Redact(err.Error()))
			}
			blocks[i] = b.String()
		}()
	}
	wg.Wait()
	ok := true
	for i := range tiles {
		fmt.Fprint(stdout, blocks[i])
		ok = ok && oks[i]
	}
	return ok
}

// printSteps writes the block of tile t: a header line, one line per step
// and the hint after the first step of each failing class. It returns
// false if a step failed.
func printSteps(w io.Writer, t config.Tile, steps []source.TraceStep) bool {
	if t.Template != "" {
		fmt.Fprintf(w, "tile %s (%s)\n", t.ID, t.Template)
	} else {
		fmt.Fprintf(w, "tile %s\n", t.ID)
	}
	ok := true
	hinted := map[string]bool{}
	for _, s := range steps {
		// Results, labels and messages may come from the service.
		for _, f := range []*string{&s.Method, &s.Path, &s.Label, &s.Result, &s.ErrorClass, &s.Error} {
			*f = source.StripControl(*f, false)
		}
		line := "  " + s.Kind
		if s.Kind == source.StepValue {
			line += " " + s.Label
		} else {
			status := "-"
			if s.Status != 0 {
				status = fmt.Sprint(s.Status)
			}
			line += fmt.Sprintf(" %s %s %s %dms", s.Method, s.Path, status, s.DurationMs)
		}
		switch {
		case s.Error != "":
			ok = false
			if s.ErrorClass != "" {
				line += " " + s.ErrorClass + ":"
			} else {
				line += " error:"
			}
			line += " " + s.Error
		case s.Kind == source.StepValue:
			line += " = " + s.Result
		}
		fmt.Fprintln(w, line)
		if s.Error != "" && !hinted[s.ErrorClass] {
			hinted[s.ErrorClass] = true
			if h := hint(t, s.ErrorClass); h != "" {
				fmt.Fprintln(w, "  hint: "+h)
			}
		}
		if s.Body != "" {
			for _, l := range strings.Split(s.Body, "\n") {
				fmt.Fprintln(w, "    > "+l)
			}
		}
	}
	return ok
}

// hint is the tile's hint for class (its template's meta.hints), else the
// default hint of the class.
func hint(t config.Tile, class string) string {
	if h := t.Hints[class]; h != "" {
		return h
	}
	return source.DefaultHints[class]
}
