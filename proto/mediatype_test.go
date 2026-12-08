package proto

import "testing"

func TestIsMimeType(t *testing.T) {
	for _, c := range []struct {
		mime string
		want bool
	}{
		{"image/png", true},
		{"application/vnd.api+json", true},
		{"audio/ogg", true},
		{"", false},
		{"image", false},
		{"image/", false},
		{"/png", false},
		{"image/png; charset=x", false},
		{"image/pn g", false},
		{"image/png\n", false},
	} {
		if got := IsMimeType(c.mime); got != c.want {
			t.Errorf("IsMimeType(%q) = %v, want %v", c.mime, got, c.want)
		}
	}
}

func TestIsMediaType(t *testing.T) {
	for _, c := range []struct {
		msgtype string
		want    bool
	}{
		{"m.image", true},
		{"m.file", true},
		{"m.audio", true},
		{"m.video", true},
		{"m.text", false},
		{"m.emote", false},
		{"m.notice", false},
		{"m.location", false},
		{"image", false},
		{"", false},
	} {
		if got := IsMediaType(c.msgtype); got != c.want {
			t.Errorf("IsMediaType(%q) = %v, want %v", c.msgtype, got, c.want)
		}
	}
}
