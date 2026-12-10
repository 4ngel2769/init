package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"init/internal/bank"
)

func TestPackIsReproducible(t *testing.T) {
	dir := t.TempDir()
	cat := filepath.Join(dir, "catalog")
	if err := os.MkdirAll(cat, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cat, "thirdparty.json"), []byte(`{"apps":[{"id":"a","name":"A","install":{"type":"pm","package":"a"}}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out1 := filepath.Join(t.TempDir(), "bank1.tar.gz")
	out2 := filepath.Join(t.TempDir(), "bank2.tar.gz")
	for _, out := range []string{out1, out2} {
		if code := packCmd([]string{"-dir", dir, "-version", "bank-1", "-out", out}); code != 0 {
			t.Fatalf("packCmd(%s) = %d", out, code)
		}
	}
	one, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	two, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(one, two) {
		t.Fatal("packing the same content twice produced different archives")
	}
	man, err := bank.ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if man.Version != "bank-1" || man.Files["catalog/thirdparty.json"].SHA256 == "" {
		t.Fatalf("manifest = %+v", man)
	}
}
