//go:build tuwunel

package apply

// The display name a seat's nickname becomes, against a real Tuwunel with the setting a team's
// homeserver is rendered with (`enable_set_displayname = false`): `go test -tags tuwunel` with
// FAKEHS_TUWUNEL_BIN naming the binary. Whether the admin API writes a display name while the
// server refuses a user's own is what the fake homeserver cannot say.

import (
	"context"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/tuwunelhs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
)

func TestTuwunelAdminSetsADisplayNameWhileUsersMayNot(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Budget)
	defer cancel()
	hs := tuwunelhs.StartWith(ctx, t, server, tuwunelhs.Options{
		DatabasePath: t.TempDir() + "/db", Extra: "enable_set_displayname = false\n",
	})
	a := realAdmin(ctx, t, hs)
	id := user(coord)

	if err := a.SetDisplayName(ctx, id, "Scribe"); err != nil {
		t.Fatalf("SetDisplayName with enable_set_displayname off: %v", err)
	}
	got, found, err := a.Account(ctx, id)
	if err != nil || !found {
		t.Fatalf("Account: found %v, %v", found, err)
	}
	if got.DisplayName != "Scribe" {
		t.Fatalf("the display name reads back as %q, want Scribe: the admin API's write is not kept with the setting off", got.DisplayName)
	}

	if err := a.SetDisplayName(ctx, id, "Reviewer"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if got, _, err = a.Account(ctx, id); err != nil || got.DisplayName != "Reviewer" {
		t.Fatalf("after a rename the name is %q, %v; want Reviewer", got.DisplayName, err)
	}
}
