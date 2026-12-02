package settings

import (
	"slices"
	"testing"
)

func TestEnvKeysWithPrefix(t *testing.T) {
	tests := []struct {
		name string
		data string
		want []string
	}{
		{"none", `{"env":{"FOO":"1"}}`, nil},
		{"no env", `{"hooks":{}}`, nil},
		{"listed sorted", `{"env":{"ZASLON_PRESET":"x","A":"1","ZASLON_AUDIT_ENABLED":"false"}}`, []string{"ZASLON_AUDIT_ENABLED", "ZASLON_PRESET"}},
		{"lower case", `{"env":{"zaslon_config":"/tmp/c"}}`, []string{"zaslon_config"}},
		{"env not an object", `{"env":"ZASLON_X"}`, nil},
		{"broken json", `{`, nil},
		{"empty", ``, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EnvKeysWithPrefix([]byte(tt.data), "ZASLON_"); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
