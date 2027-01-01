package apply

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
)

// Preview answers what a member verb would act on, and refuses as it would, from the roster.
func TestPreviewNamesTheHandleOrRefuses(t *testing.T) {
	const taken = "myrepo.1+desk.podman"
	f := RosterFile{Members: map[string]Member{taken: {State: MemberEnrolled}}}
	add := MemberRequest{Op: OpMemberAdd, Prefix: "myrepo+desk.podman", Kind: "podman", Next: true, Credential: CredPassword}
	h, err := Preview(declare.Team{}, f, add)
	if err != nil || h != "myrepo.2+desk.podman" {
		t.Fatalf("add: %q, %v", h, err)
	}
	add.Next, add.Seat = false, 1
	if _, err = Preview(declare.Team{}, f, add); err == nil {
		t.Fatal("an add of a taken seat is previewed")
	}
	if _, err = Preview(declare.Team{}, f, MemberRequest{Op: OpMemberPark, Handle: "x"}); err == nil {
		t.Fatal("a park of no handle is previewed")
	}
	if len(f.Members) != 1 {
		t.Fatalf("the roster changed: %v", f.Members)
	}
}
