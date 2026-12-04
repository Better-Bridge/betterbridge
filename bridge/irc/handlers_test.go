package birc

import (
	"testing"

	"github.com/lrstanley/girc"
)

const testChannel = "#chan"

func TestFormatJoinLeaveText(t *testing.T) {
	src := func(name, ident, host string) *girc.Source {
		return &girc.Source{Name: name, Ident: ident, Host: host}
	}

	cases := []struct {
		name    string
		event   girc.Event
		verbose bool
		want    string
	}{
		{
			name:  "join",
			event: girc.Event{Source: src(testNick, testNick, "host"), Command: "JOIN", Params: []string{testChannel}},
			want:  "alice joins",
		},
		{
			name:  "part",
			event: girc.Event{Source: src(testNick, testNick, "host"), Command: "PART", Params: []string{testChannel}},
			want:  "alice parts",
		},
		{
			name:  "quit",
			event: girc.Event{Source: src(testNick, testNick, "host"), Command: "QUIT", Params: []string{"Bye"}},
			want:  "alice quits",
		},
		{
			name:  "kick with reason",
			event: girc.Event{Source: src("vjt", "vjt", "host"), Command: girc.KICK, Params: []string{testChannel, testNick, "spam"}},
			want:  "vjt kicked alice (spam)",
		},
		{
			name:  "kick without reason",
			event: girc.Event{Source: src("vjt", "vjt", "host"), Command: girc.KICK, Params: []string{testChannel, testNick}},
			want:  "vjt kicked alice",
		},
		{
			name:    "verbose join",
			event:   girc.Event{Source: src(testNick, testNick, "host.example"), Command: "JOIN", Params: []string{testChannel}},
			verbose: true,
			want:    "alice (alice@host.example) joins",
		},
		{
			name:    "verbose kick",
			event:   girc.Event{Source: src("vjt", "vjt", "host.example"), Command: girc.KICK, Params: []string{testChannel, testNick, "bye"}},
			verbose: true,
			want:    "vjt (vjt@host.example) kicked alice (bye)",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := formatJoinLeaveText(c.event, c.verbose)
			if got != c.want {
				t.Errorf("formatJoinLeaveText() = %q, want %q", got, c.want)
			}
		})
	}
}
