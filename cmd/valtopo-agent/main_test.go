package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"
)

// TestTokenSecretStaysOutOfUsage checks that the Token Secret from the environment is used, but never printed by
// the flag package's usage text after a mistyped flag or --help.
func TestTokenSecretStaysOutOfUsage(t *testing.T) {
	secret := "vt_sec_" + strings.Repeat("s", 40)
	t.Setenv("VALTOPO_TOKEN_ID", "vt_id_8Qm3Lw7aC2RkPz9xYt4N")
	t.Setenv("VALTOPO_TOKEN_SECRET", secret)
	for _, args := range [][]string{{"--no-such-flag"}, {"--help"}} {
		var output bytes.Buffer
		flags := flag.NewFlagSet("install", flag.ContinueOnError)
		flags.SetOutput(&output)
		token := tokenFlags(flags)
		if err := token.parse(flags, args); err == nil {
			t.Fatalf("%v must fail to parse", args)
		}
		if strings.Contains(output.String(), "vt_sec_s") || strings.Contains(output.String(), "8Qm3Lw7a") {
			t.Fatalf("%v printed the token:\n%s", args, output.String())
		}
	}

	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	token := tokenFlags(flags)
	if err := token.parse(flags, nil); err != nil || *token.secret != secret || token.check() != nil {
		t.Fatalf("the environment must supply the token: %v", err)
	}
	flags = flag.NewFlagSet("install", flag.ContinueOnError)
	token = tokenFlags(flags)
	if err := token.parse(flags, []string{"--token-id", "vt_id_other"}); err != nil || *token.id != "vt_id_other" || *token.secret != secret {
		t.Fatalf("a flag must win over the environment: %v %q", err, *token.id)
	}
}

// TestCleanDropsEscapes checks that database text printed by the CLI cannot carry terminal escape sequences.
func TestCleanDropsEscapes(t *testing.T) {
	if got := clean("prod\x1b]0;title\x07\x1b[2J\u202e"); got != "prod]0;title[2J" {
		t.Fatalf("unexpected text: %q", got)
	}
}
