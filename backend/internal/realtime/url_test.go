package realtime

import "testing"

func TestURLHasNoKey(t *testing.T) {
	got, err := URL("https://laamo.eurobase.app/")
	if err != nil {
		t.Fatal(err)
	}
	if want := "wss://laamo.eurobase.app/v1/realtime"; got != want {
		t.Fatalf("URL = %q, want %q", got, want)
	}
	if _, err := URL("ftp://x"); err == nil {
		t.Fatal("ftp scheme accepted")
	}
}
