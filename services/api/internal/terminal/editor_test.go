package terminal

import "testing"

func TestValidateEditableText(t *testing.T) {
	for _, tc := range []struct {
		name    string
		data    []byte
		wantErr bool
	}{
		{name: "utf8 text", data: []byte("hello\nمرحبا")},
		{name: "empty file", data: []byte{}},
		{name: "binary nul", data: []byte{'a', 0, 'b'}, wantErr: true},
		{name: "invalid utf8", data: []byte{0xff, 0xfe}, wantErr: true},
		{name: "too large", data: make([]byte, MaxEditableFile+1), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateEditableText(tc.data)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidateEditableText() error=%v wantErr=%v", err, tc.wantErr)
			}
		})
	}
}
