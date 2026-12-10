package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
)

// descDB builds a sync database with one desc entry per package.
func descDB(t *testing.T, packages ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, pkg := range packages {
		body := "%NAME%\n" + pkg + "\n\n%VERSION%\n1-1\n"
		hdr := &tar.Header{Name: pkg + "-1-1/desc", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadDesc(t *testing.T) {
	db := descDB(t, "firefox", "htop", "pacman")
	names := map[string]bool{}
	if err := readDesc(bytes.NewReader(db), names); err != nil {
		t.Fatalf("readDesc: %v", err)
	}
	for _, want := range []string{"firefox", "htop", "pacman"} {
		if !names[want] {
			t.Errorf("%s missing from %v", want, names)
		}
	}
	if len(names) != 3 {
		t.Errorf("parsed %d names, want 3: %v", len(names), names)
	}
}

func TestReadDescRejectsGarbage(t *testing.T) {
	if err := readDesc(strings.NewReader("not a gzip stream"), map[string]bool{}); err == nil {
		t.Fatal("want an error for a non-gzip database")
	}
}

func TestArcoCategoryMapping(t *testing.T) {
	for id, want := range map[string]string{
		"browsers":      "web",
		"developer":     "dev",
		"communication": "comms",
		"gaming-tools":  "gaming",
		"theming":       "util",
	} {
		if got := arcoCategory[id]; got != want {
			t.Errorf("arcoCategory[%s] = %q, want %q", id, got, want)
		}
	}
}
