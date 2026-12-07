package httpapi

import "testing"

func TestHostKeyProbeStatusComparesPinnedKey(t *testing.T) {
	key := []byte{1, 2, 3, 4}
	cases := []struct {
		name               string
		presented, trusted []byte
		want               string
	}{
		{name: "no pin", presented: key, want: "untrusted"},
		{name: "matching pin", presented: key, trusted: []byte{1, 2, 3, 4}, want: "trusted"},
		{name: "rotated key", presented: []byte{4, 3, 2, 1}, trusted: key, want: "mismatch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hostKeyProbeStatus(tc.presented, tc.trusted); got != tc.want {
				t.Fatalf("hostKeyProbeStatus()=%q want %q", got, tc.want)
			}
		})
	}
}
