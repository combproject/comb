package build

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// untar extracts a tar (optionally gzip-compressed) archive into dst.
func untar(r io.Reader, dst string) error {
	// Peek at the first two bytes to detect gzip.
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		if err == io.EOF {
			return nil // empty context
		}
		return err
	}
	full := io.MultiReader(strings.NewReader(string(header[:])), r)
	if header[0] == 0x1f && header[1] == 0x8b {
		gz, err := gzip.NewReader(full)
		if err != nil {
			return fmt.Errorf("gzip reader: %w", err)
		}
		defer gz.Close()
		return extractTar(tar.NewReader(gz), dst)
	}
	return extractTar(tar.NewReader(full), dst)
}

func extractTar(tr *tar.Reader, dst string) error {
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		// Security: prevent path traversal
		target := filepath.Join(dst, filepath.Clean("/"+hdr.Name))
		if !strings.HasPrefix(target, dst+string(os.PathSeparator)) && target != dst {
			continue
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(hdr.Mode)|0100); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			f.Close()
			if err != nil {
				return err
			}
		case tar.TypeSymlink:
			os.MkdirAll(filepath.Dir(target), 0755)
			os.Symlink(hdr.Linkname, target)
		case tar.TypeLink:
			linkTarget := filepath.Join(dst, filepath.Clean("/"+hdr.Linkname))
			os.MkdirAll(filepath.Dir(target), 0755)
			os.Link(linkTarget, target)
		}
	}
}
