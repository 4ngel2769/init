package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"init/internal/bank"
)

// packCmd writes bank.json and the release tarball together.
func packCmd(args []string) int {
	fs := flag.NewFlagSet("pack", flag.ContinueOnError)
	dir := fs.String("dir", ".", "bank directory")
	out := fs.String("out", "", "output tarball (default DIR/../dist/bank.tar.gz)")
	version := fs.String("version", "", "bank version, usually the release tag")
	name := fs.String("name", "official", "bank name")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *version == "" {
		fmt.Fprintln(os.Stderr, "banktool: -version is required so a bank never changes under the same tag")
		return 2
	}
	target := *out
	if target == "" {
		target = filepath.Join(*dir, "..", "dist", "bank.tar.gz")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
		return 1
	}

	man, err := bank.BuildManifest(*dir, *name, *version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
		return 1
	}
	// Re-packing the same version must produce the same bytes, so keep the
	// first creation time instead of stamping a new one on every run.
	if prev, err := bank.ReadManifest(*dir); err == nil && prev.Version == *version && prev.Created != "" {
		man.Created = prev.Created
	}
	man.Counts = countEntries(*dir)
	if err := bank.WriteManifest(*dir, man); err != nil {
		fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
		return 1
	}
	if err := writeTarGz(*dir, target); err != nil {
		fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
		return 1
	}
	sum, size, err := hashFile(target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
		return 1
	}
	if err := os.WriteFile(target+".sha256", []byte(sum+"  "+filepath.Base(target)+"\n"), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "banktool: %v\n", err)
		return 1
	}
	fmt.Printf("packed %s: %d files, %d bytes, sha256 %s\n", target, len(man.Files), size, sum)
	return 0
}

// writeTarGz packs dir with deterministic metadata so the same content always
// produces the same archive.
func writeTarGz(dir, out string) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err != nil {
		return err
	}
	gz.Header.ModTime = time.Unix(0, 0)
	gz.Header.OS = 255
	tw := tar.NewWriter(gz)
	epoch := time.Unix(0, 0)
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		hdr.ModTime = epoch
		hdr.AccessTime = epoch
		hdr.ChangeTime = epoch
		hdr.Uid, hdr.Gid = 0, 0
		hdr.Uname, hdr.Gname = "", ""
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		_, err = io.Copy(tw, in)
		cerr := in.Close()
		if err != nil {
			return err
		}
		return cerr
	})
	if err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}
