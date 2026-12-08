package main

import (
	"flag"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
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
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		if err == nil {
			fmt.Fprint(stderr, usage)
		}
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
