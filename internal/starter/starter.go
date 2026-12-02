// Package starter contains a generated snapshot of the maintained starter.
package starter

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed template.zip
var archive []byte

//go:embed template.sha256
var checksum string

const Version = "0.1.0"

func Extract(directory string) error {
	if fmt.Sprintf("%x", sha256.Sum256(archive)) != strings.TrimSpace(checksum) {
		return fmt.Errorf("starter checksum mismatch")
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return err
	}
	for _, entry := range reader.File {
		if !fs.ValidPath(entry.Name) || strings.Contains(entry.Name, "\\") || entry.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe template path")
		}
		path := filepath.Join(directory, filepath.FromSlash(entry.Name))
		if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		source, e := entry.Open()
		if e != nil {
			return e
		}
		data, e := io.ReadAll(io.LimitReader(source, 2<<20))
		source.Close()
		if e != nil {
			return e
		}
		if err = os.WriteFile(path, data, 0644); err != nil {
			return err
		}
	}
	return nil
}
