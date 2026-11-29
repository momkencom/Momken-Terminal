package terminal

import "testing"

func TestDimensionsValidate(t *testing.T) {
	tests := []struct {
		name    string
		size    Dimensions
		wantErr bool
	}{
		{name: "normal terminal", size: Dimensions{Cols: 120, Rows: 36}},
		{name: "minimum dimensions", size: Dimensions{Cols: 20, Rows: 5}},
		{name: "zero columns", size: Dimensions{Cols: 0, Rows: 24}, wantErr: true},
		{name: "too few columns", size: Dimensions{Cols: 19, Rows: 24}, wantErr: true},
		{name: "too many columns", size: Dimensions{Cols: 501, Rows: 24}, wantErr: true},
		{name: "too few rows", size: Dimensions{Cols: 80, Rows: 4}, wantErr: true},
		{name: "too many rows", size: Dimensions{Cols: 80, Rows: 301}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.size.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
