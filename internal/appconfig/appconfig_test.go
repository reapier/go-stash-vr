package appconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseBool(t *testing.T) {
	for _, v := range []string{"1", "true", "TRUE", " yes ", "On"} {
		if !ParseBool(v) {
			t.Errorf("ParseBool(%q) = false, want true", v)
		}
	}
	for _, v := range []string{"", "0", "false", "False", "no", "off"} {
		if ParseBool(v) {
			t.Errorf("ParseBool(%q) = true, want false", v)
		}
	}
}

func TestLoadDotEnvDoesNotOverrideEnvironment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := "API_URL=https://from-file/graphql\nAPI_KEY=\"quoted-key\"\n# comment\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("API_URL", "https://from-env/graphql")
	t.Setenv("API_KEY", "")
	os.Unsetenv("API_KEY")
	if err := LoadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("API_URL"); got != "https://from-env/graphql" {
		t.Fatalf("API_URL = %q, want env value", got)
	}
	if got := os.Getenv("API_KEY"); got != "quoted-key" {
		t.Fatalf("API_KEY = %q, want file value", got)
	}
}
