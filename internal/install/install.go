// Package install holds the tmux snippet that `litty install` writes and the
// ~/.tmux.conf.local edits it prints.
package install

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"litty/packs"
)

//go:embed litty.tmux
var snippet string

// safePath is the set of binary paths that may sit unquoted inside tmux
// shell-command strings.
var safePath = regexp.MustCompile(`^/[A-Za-z0-9/._-]*$`)

// Render returns the snippet with @LITTY@ replaced by the absolute binary
// path bin. It refuses a path that is not absolute or has a character outside
// [A-Za-z0-9/._-].
func Render(bin string) (string, error) {
	if !safePath.MatchString(bin) {
		return "", fmt.Errorf("binary path %q must be absolute and use only [A-Za-z0-9/._-]", bin)
	}
	return strings.ReplaceAll(snippet, "@LITTY@", bin), nil
}

// Edits returns the three ~/.tmux.conf.local edits of the design (file 21),
// with bin filled in. bin must already have passed Render.
func Edits(bin string) string {
	return `Make these three edits to ~/.tmux.conf.local:

1. After the user-customizations section, directly above the "# -- tpm" block, add:

     source-file -q ~/.config/litty/litty.tmux

2. In tmux_conf_theme_status_right, replace "%R" with:

     #(` + bin + ` status) , %R

   and replace "#{pairing}" with:

     #{?#{e|>:#{session_attached},#{?@litty_cc,2,1}},⚇ ,}

3. At the end of tmux_conf_theme_window_status_format and of
   tmux_conf_theme_window_status_current_format, append:

     #{?@litty_attention, ⚑,}
`
}

// CopyPacks copies each rule pack into dir (RULESDIR) with mode 0600. A pack
// whose file already exists is left as it is, edited or not, and listed in
// kept: a person's changes are never overwritten.
func CopyPacks(dir string) (copied, kept []string, err error) {
	names, err := fs.Glob(packs.FS, "*.rules")
	if err != nil {
		return nil, nil, err
	}
	for _, name := range names {
		src, err := packs.FS.ReadFile(name)
		if err != nil {
			return copied, kept, err
		}
		// O_EXCL: create only, so a symlink or an existing file is never followed or replaced.
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			kept = append(kept, name)
			continue
		}
		if err != nil {
			return copied, kept, err
		}
		_, err = f.Write(src)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return copied, kept, err
		}
		copied = append(copied, name)
	}
	return copied, kept, nil
}
