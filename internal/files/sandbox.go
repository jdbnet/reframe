// Package files decides which paths the app may touch.
package files

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Root is a directory offered in the file browser.
type Root struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Sandbox limits the app to its roots. The desktop build is unrestricted and uses Roots only as
// shortcuts.
type Sandbox struct {
	Roots        []Root
	Unrestricted bool
	// Private is never reachable, even from inside a root, apart from roots that sit inside it.
	Private string
}

var ErrOutside = errors.New("path is outside the allowed folders")

// Resolve follows symlinks as far as the path exists, so a link cannot lead out of a root.
func Resolve(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%q is not a full path", path)
	}
	path = filepath.Clean(path)
	rest := ""
	for {
		real, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Join(real, rest), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		// A dangling link would be followed on write.
		if _, lerr := os.Lstat(path); lerr == nil {
			return "", ErrOutside
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		rest = filepath.Join(filepath.Base(path), rest)
		path = parent
	}
}

// Within reports whether child is parent or sits under it. Both must be clean.
func Within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))))
}

// Check returns the real path, or an error when the app may not use it.
func (s Sandbox) Check(path string) (string, error) {
	real, err := Resolve(path)
	if err != nil {
		return "", err
	}
	if s.Unrestricted {
		return real, nil
	}
	private := ""
	if s.Private != "" {
		if private, err = Resolve(s.Private); err != nil {
			return "", err
		}
	}
	for _, root := range s.Roots {
		rr, err := Resolve(root.Path)
		if err != nil || !Within(rr, real) {
			continue
		}
		if private != "" && Within(private, real) && !Within(private, rr) {
			continue
		}
		return real, nil
	}
	return "", ErrOutside
}

// Parent is the folder above, or "" when that would leave the sandbox.
func (s Sandbox) Parent(path string) string {
	parent := filepath.Dir(path)
	if parent == path {
		return ""
	}
	if _, err := s.Check(parent); err != nil {
		return ""
	}
	return parent
}
