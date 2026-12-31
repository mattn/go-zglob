package zglob

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"github.com/mattn/go-zglob/fastwalk"
)

var (
	envre = regexp.MustCompile(`^(\$[a-zA-Z][a-zA-Z0-9_]+|\$\([a-zA-Z][a-zA-Z0-9_]+\))$`)
	mu    sync.Mutex
)

type zenv struct {
	dirmask string
	fre     *regexp.Regexp
	pattern string
	root    string
}

func toSlash(path string) string {
	if filepath.Separator == '/' {
		return path
	}
	var buf bytes.Buffer
	cc := []rune(path)
	for i := 0; i < len(cc); i++ {
		if i < len(cc)-1 && cc[i] == '\\' && (cc[i+1] == '{' || cc[i+1] == '}') {
			buf.WriteRune(cc[i])
			buf.WriteRune(cc[i+1])
			i++
		} else if cc[i] == '\\' {
			buf.WriteRune('/')
		} else {
			buf.WriteRune(cc[i])
		}
	}
	return buf.String()
}

// closed reports whether the closing bracket is in the rest of the pattern.
// Without it, the opening bracket is an ordinary character.
func closed(rest []rune, bracket rune) bool {
	for _, c := range rest {
		if c == bracket {
			return true
		}
	}
	return false
}

// bracketClass translates the bracket class that cc starts with to a regexp.
// It also returns the index of the closing bracket. The class is empty if there
// is nothing between the brackets.
func bracketClass(cc []rune) (string, int) {
	var b strings.Builder
	n := 0
	for j := 1; j < len(cc); j++ {
		if cc[j] == ']' {
			n = j
			break
		} else if cc[j] == '\\' && j+1 < len(cc) {
			// A backslash escapes the next character inside a class
			// too; emit it as a literal instead of a regexp escape.
			j++
			fmt.Fprintf(&b, "\\x{%X}", cc[j])
		} else {
			b.WriteRune(cc[j])
		}
	}
	class := b.String()
	if class == "" {
		return "", n
	}
	if len(class) > 1 && class[0] == '!' {
		// [!abc] negates the class, same as [^abc].
		class = "^" + class[1:]
	}
	return "[" + class + "]", n
}

// alternative returns the part of a brace section up to the next comma or the
// closing brace.
func alternative(cc []rune) []rune {
	for i, c := range cc {
		if c == ',' || c == '}' {
			return cc[:i]
		}
	}
	return cc
}

// closesPattern reports whether the first closing brace ends the pattern.
func closesPattern(cc []rune) bool {
	for i, c := range cc {
		if c == '}' {
			return i == len(cc)-1
		}
	}
	return false
}

func New(pattern string) (*zenv, error) {
	globmask := ""
	root := ""
	for n, i := range strings.Split(toSlash(pattern), "/") {
		if root == "" && (strings.ContainsAny(i, "*{[\\") || strings.Contains(i, "!(")) {
			if globmask == "" {
				root = "."
			} else {
				root = toSlash(globmask)
			}
		}
		if n == 0 && i == "~" {
			if runtime.GOOS == "windows" {
				i = os.Getenv("USERPROFILE")
			} else {
				i = os.Getenv("HOME")
			}
		}
		if envre.MatchString(i) {
			name := strings.Trim(i[1:], "()")
			i = strings.Trim(os.Getenv(name), `"`)
		}

		globmask = path.Join(globmask, i)
		if n == 0 {
			if runtime.GOOS == "windows" && filepath.VolumeName(i) != "" {
				globmask = i + "/"
			} else if len(globmask) == 0 {
				globmask = "/"
			}
		}
	}
	if root == "" {
		return &zenv{
			dirmask: "",
			fre:     nil,
			pattern: pattern,
			root:    "",
		}, nil
	}
	if globmask == "" {
		globmask = "."
	}
	globmask = toSlash(path.Clean(globmask))

	cc := []rune(globmask)
	var dirmask strings.Builder
	var filemask strings.Builder
	staticDir := true
	for i := 0; i < len(cc); i++ {
		if i < len(cc)-1 && cc[i] == '\\' {
			i++
			fmt.Fprintf(&filemask, "[\\x{%X}]", cc[i])
			if staticDir {
				dirmask.WriteRune(cc[i])
			}
		} else if cc[i] == '*' {
			staticDir = false
			if i+1 < len(cc) && cc[i+1] == '*' {
				atComponentStart := i == 0 || cc[i-1] == '/'
				if atComponentStart && i+2 < len(cc) && cc[i+2] == '/' {
					// Newlines are valid in file names. Let ** match them too.
					filemask.WriteString("(?s:.*/)?")
					i += 2
				} else if atComponentStart && i+2 == len(cc) {
					// Trailing ** as a whole path component (issue #38).
					filemask.WriteString("(?s:.*)")
					i++
				} else {
					// **.go / foo**: same as a single *, not recursive.
					filemask.WriteString("[^/]*")
					i++
				}
			} else {
				filemask.WriteString("[^/]*")
			}
		} else if cc[i] == '[' { // range
			staticDir = false
			if !closed(cc[i+1:], ']') {
				filemask.WriteString("[\\x{5B}]")
				continue
			}
			class, n := bracketClass(cc[i:])
			i += n
			if class != "" {
				filemask.WriteString(class)
				continue
			}
		} else {
			if cc[i] == '{' && closed(cc[i+1:], '}') {
				staticDir = false
				var b strings.Builder
				for j := i + 1; j < len(cc); j++ {
					if cc[j] == ',' {
						b.WriteByte('|')
					} else if cc[j] == '}' {
						i = j
						break
					} else if rest := alternative(cc[j:]); cc[j] == '*' {
						// An alternative starts a component if the brace does.
						atComponentStart := cc[j-1] == '/' ||
							(j-1 == i || cc[j-1] == ',') && (i == 0 || cc[i-1] == '/')
						if atComponentStart && len(rest) > 2 && rest[1] == '*' && rest[2] == '/' {
							b.WriteString("(?s:.*/)?")
							j += 2
						} else if atComponentStart && len(rest) == 2 && rest[1] == '*' && closesPattern(cc[j+2:]) {
							b.WriteString("(?s:.*)")
							j++
						} else {
							b.WriteString("[^/]*")
						}
					} else if cc[j] == '[' && len(rest) > 2 && closed(rest[1:], ']') && rest[1] != ']' {
						class, n := bracketClass(rest)
						b.WriteString(class)
						j += n
					} else {
						c := cc[j]
						if c == '/' {
							b.WriteRune(c)
						} else if ('0' <= c && c <= '9') || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || 255 < c {
							b.WriteRune(c)
						} else {
							fmt.Fprintf(&b, "[\\x{%X}]", c)
						}
					}
				}
				if pattern := b.String(); pattern != "" {
					filemask.WriteByte('(')
					filemask.WriteString(pattern)
					filemask.WriteByte(')')
					continue
				}
			} else if i < len(cc)-1 && cc[i] == '!' && cc[i+1] == '(' && closed(cc[i+2:], ')') {
				i++
				var b strings.Builder
				for j := i + 1; j < len(cc); j++ {
					if cc[j] == ')' {
						i = j
						break
					} else {
						c := cc[j]
						fmt.Fprintf(&b, "[^\\x{%X}/]*", c)
					}
				}
				if pattern := b.String(); pattern != "" {
					if dirmask.Len() == 0 {
						m := filemask.String()
						dirmask.WriteString(m)
						root = m
					}
					filemask.WriteString(pattern)
					continue
				}
			}
			c := cc[i]
			if c == '/' || ('0' <= c && c <= '9') || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || 255 < c {
				filemask.WriteRune(c)
			} else {
				fmt.Fprintf(&filemask, "[\\x{%X}]", c)
			}
			if staticDir {
				dirmask.WriteRune(c)
			}
		}
	}
	if m := filemask.String(); len(m) > 0 && m[len(m)-1] == '/' {
		if root == "" {
			root = m
		}
		filemask.WriteString("[^/]*")
	}
	var pat string
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		pat = "^(?i:" + filemask.String() + ")$"
	} else {
		pat = "^" + filemask.String() + "$"
	}
	fre, err := regexp.Compile(pat)
	if err != nil {
		return nil, err
	}
	return &zenv{
		dirmask: path.Dir(dirmask.String()) + "/",
		fre:     fre,
		pattern: pattern,
		root:    filepath.Clean(root),
	}, nil
}

func Glob(pattern string) ([]string, error) {
	return glob(pattern, false)
}

func GlobFollowSymlinks(pattern string) ([]string, error) {
	return glob(pattern, true)
}

func glob(pattern string, followSymlinks bool) ([]string, error) {
	zenv, err := New(pattern)
	if err != nil {
		return nil, err
	}
	if zenv.root == "" {
		_, err := os.Stat(pattern)
		if err != nil {
			return nil, os.ErrNotExist
		}
		return []string{pattern}, nil
	}
	relative := !filepath.IsAbs(pattern)
	matches := []string{}

	err = fastwalk.FastWalk(zenv.root, func(path string, info os.FileMode) error {
		if path == zenv.root && info.IsDir() {
			return nil
		}
		if zenv.root == "." && len(zenv.root) < len(path) {
			path = path[len(zenv.root)+1:]
		}
		path = filepath.ToSlash(path)

		if followSymlinks && info == os.ModeSymlink {
			followedPath, err := filepath.EvalSymlinks(path)
			if err == nil {
				fi, err := os.Lstat(followedPath)
				if err == nil && fi.IsDir() {
					return fastwalk.TraverseLink
				}
			}
		}

		if info.IsDir() {
			if zenv.fre.MatchString(path) {
				mu.Lock()
				matches = append(matches, path)
				mu.Unlock()
				return nil
			}
			if len(path) < len(zenv.dirmask) && !strings.HasPrefix(zenv.dirmask, path+"/") {
				return filepath.SkipDir
			}
		}

		if zenv.fre.MatchString(path) {
			if relative && filepath.IsAbs(path) {
				path = path[len(zenv.root)+1:]
			}
			mu.Lock()
			matches = append(matches, path)
			mu.Unlock()
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	return matches, nil
}

func Match(pattern, name string) (matched bool, err error) {
	zenv, err := New(pattern)
	if err != nil {
		return false, err
	}
	return zenv.Match(name), nil
}

func (z *zenv) Match(name string) bool {
	if z.root == "" {
		return z.pattern == name
	}

	name = filepath.ToSlash(name)

	if name == "." || name == "" || (z.root != "." && len(name) <= len(z.root)) {
		return false
	}

	if z.fre.MatchString(name) {
		return true
	}
	return false
}
