package state

import (
	"errors"
	"strings"
	"testing"
)

// Release N of the coordinator key (Plan 00002, Task 2.3): a Ping and a SendingPing may carry
// `coordinator`, which must be one of the ping's `to`; N decodes it and never writes it.

const (
	pingMark    = `"sent_ms":16`
	sendingMark = `"timeout_ms":900000`
)

// storeSampleWith is the sample store's file with the coordinator key put on the outbox ping
// (to otherID and aliceID) and on the ping in flight (to otherID).
func storeSampleWith(t *testing.T, onPing, onSending string) []byte {
	t.Helper()
	s := sampleStore(t)
	data, err := s.encode()
	check(t, err)
	text := string(data)
	for _, c := range []struct{ mark, key, value string }{
		{pingMark, "coordinator", onPing},
		{sendingMark, "coordinator", onSending},
	} {
		if c.value == "" {
			continue
		}
		if strings.Count(text, c.mark) != 1 {
			t.Fatalf("the sample holds %q %d times, want once", c.mark, strings.Count(text, c.mark))
		}
		text = strings.Replace(text, c.mark, `"`+c.key+`":"`+c.value+`",`+c.mark, 1)
	}
	return []byte(text)
}

// The accepting sample: both records name a coordinator that is one of their `to`.
func acceptingCoordinatorSample(t *testing.T) []byte {
	t.Helper()
	return storeSampleWith(t, aliceID, otherID)
}

// The refusing samples: a coordinator that is not one of `to`, on each record.
func refusingPingCoordinatorSample(t *testing.T) []byte {
	t.Helper()
	return storeSampleWith(t, agentID, "")
}

func refusingSendingCoordinatorSample(t *testing.T) []byte {
	t.Helper()
	return storeSampleWith(t, "", aliceID)
}

func TestReleaseNDecodesTheCoordinatorKey(t *testing.T) {
	got, err := DecodeStore(acceptingCoordinatorSample(t))
	if err != nil {
		t.Fatalf("N's decoder refused the accepting sample: %v", err)
	}
	if len(got.Outbox.Pings) != 1 || len(got.Outbox.Sending) != 2 || got.Outbox.Sending[1].Ping == nil {
		t.Fatalf("the sample decoded to %+v", got.Outbox)
	}
}

func TestReleaseNRefusesACoordinatorThatIsNotOneOfTo(t *testing.T) {
	for name, sample := range map[string][]byte{
		"ping":           refusingPingCoordinatorSample(t),
		"ping in flight": refusingSendingCoordinatorSample(t),
	} {
		_, err := DecodeStore(sample)
		var invalid *InvalidError
		if !errors.As(err, &invalid) {
			t.Fatalf("%s: the refusing sample decoded or failed otherwise: %v", name, err)
		}
		if !strings.Contains(err.Error(), "coordinator") {
			t.Fatalf("%s: the refusal does not name the coordinator: %v", name, err)
		}
	}
}

func TestReleaseNNeverWritesTheCoordinatorKey(t *testing.T) {
	got, err := DecodeStore(acceptingCoordinatorSample(t))
	check(t, err)
	again, err := got.encode()
	check(t, err)
	if strings.Contains(string(again), `"coordinator"`) {
		t.Fatalf("N wrote the coordinator key:\n%s", again)
	}
	plain := sampleStore(t)
	want, err := plain.encode()
	check(t, err)
	if string(again) != string(want) {
		t.Fatalf("a store read with the key re-encodes unlike the same store without it:\n%s\n%s", again, want)
	}
}

func TestAStoreWithoutTheCoordinatorKeyDecodesAsBefore(t *testing.T) {
	s := sampleStore(t)
	data, err := s.encode()
	check(t, err)
	got, err := DecodeStore(data)
	check(t, err)
	again, err := got.encode()
	check(t, err)
	if string(again) != string(data) {
		t.Fatalf("a store without the key changed on a round trip:\n%s\n%s", data, again)
	}
}
