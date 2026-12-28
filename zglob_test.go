package zglob

import (
	"errors"
	"io/ioutil"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func check(got []string, expected []string) bool {
	sort.Strings(got)
	sort.Strings(expected)
	return reflect.DeepEqual(expected, got)
}

type testZGlob struct {
	pattern  string
	expected []string
	err      string
}

var testGlobs = []testZGlob{
	{`*`, []string{`a`, `foo`, `hoo`, `zzz`}, ""},
	{`fo*`, []string{`foo`}, ""},
	{`?`, []string{`a`}, ""},
	{`?oo`, []string{`foo`, `hoo`}, ""},
	{`?oo/ba?`, []string{`foo/bar`, `foo/baz`, `hoo/bar`}, ""},
	{`fo?`, []string{`foo`}, ""},
	{`foo`, []string{`foo`}, ""},
	{`foo/*`, []string{`foo/bar`, `foo/baz`}, ""},
	{`foo/b[a]*`, []string{`foo/bar`, `foo/baz`}, ""},
	{`foo/b[a][r]*`, []string{`foo/bar`}, ""},
	{`foo/b[a-z]*`, []string{`foo/bar`, `foo/baz`}, ""},
	{`foo/b[c-z]*`, []string{}, ""},
	{`foo/b[z-c]*`, []string{}, "error parsing regexp"},
	{`foo/ba[!r]`, []string{`foo/baz`}, ""},
	{`foo/ba[^r]`, []string{`foo/baz`}, ""},
	{`foo/**`, []string{`foo/bar`, `foo/bar/baz`, `foo/bar/baz.txt`, `foo/bar/baz/noo.txt`, `foo/baz`}, ""},
	{`f*o/**`, []string{`foo/bar`, `foo/bar/baz`, `foo/bar/baz.txt`, `foo/bar/baz/noo.txt`, `foo/baz`}, ""},
	{`*oo/**`, []string{`foo/bar`, `foo/bar/baz`, `foo/bar/baz.txt`, `foo/bar/baz/noo.txt`, `foo/baz`, `hoo/bar`}, ""},
	{`*oo/b*`, []string{`foo/bar`, `foo/baz`, `hoo/bar`}, ""},
	{`*oo/bar`, []string{`foo/bar`, `hoo/bar`}, ""},
	{`*oo/*z`, []string{`foo/baz`}, ""},
	{`foo/**/*`, []string{`foo/bar`, `foo/bar/baz`, `foo/bar/baz.txt`, `foo/bar/baz/noo.txt`, `foo/baz`}, ""},
	{`*oo/**/*`, []string{`foo/bar`, `foo/bar/baz`, `foo/bar/baz.txt`, `foo/bar/baz/noo.txt`, `foo/baz`, `hoo/bar`}, ""},
	{`*oo/*.txt`, []string{}, ""},
	{`*oo/*/*.txt`, []string{`foo/bar/baz.txt`}, ""},
	{`*oo/**/*.txt`, []string{`foo/bar/baz.txt`, `foo/bar/baz/noo.txt`}, ""},
	{`doo`, nil, "file does not exist"},
	{`./f*`, []string{`foo`}, ""},
	{`**/bar/**/*.txt`, []string{`foo/bar/baz.txt`, `foo/bar/baz/noo.txt`}, ""},
	{`**/bar/**/*.{jpg,png}`, []string{`zzz/bar/baz/joo.png`, `zzz/bar/baz/zoo.jpg`}, ""},
	{`zzz/bar/baz/zoo.{jpg,png}`, []string{`zzz/bar/baz/zoo.jpg`}, ""},
	{`zzz/bar/{baz,z}/zoo.jpg`, []string{`zzz/bar/baz/zoo.jpg`}, ""},
	{`zzz/nar/\{noo,x\}/joo.png`, []string{`zzz/nar/{noo,x}/joo.png`}, ""},
	{`zzz/nar/\{noo,x\}`, []string{`zzz/nar/{noo,x}`}, ""},
	{`zzz/nar/\{界\}`, []string{`zzz/nar/{界}`}, ""},
}

func fatalIf(err error) {
	if err != nil {
		panic(err.Error())
	}
}

func setup() (string, string) {
	tmpdir, err := ioutil.TempDir("", "zglob")
	fatalIf(err)

	fatalIf(os.Mkdir(filepath.Join(tmpdir, "a"), 0755))
	fatalIf(os.MkdirAll(filepath.Join(tmpdir, "foo/baz"), 0755))
	fatalIf(os.MkdirAll(filepath.Join(tmpdir, "foo/bar"), 0755))
	fatalIf(ioutil.WriteFile(filepath.Join(tmpdir, "foo/bar/baz.txt"), []byte{}, 0644))
	fatalIf(os.MkdirAll(filepath.Join(tmpdir, "foo/bar/baz"), 0755))
	fatalIf(ioutil.WriteFile(filepath.Join(tmpdir, "foo/bar/baz/noo.txt"), []byte{}, 0644))
	fatalIf(os.MkdirAll(filepath.Join(tmpdir, "hoo/bar"), 0755))
	fatalIf(ioutil.WriteFile(filepath.Join(tmpdir, "foo/bar/baz.txt"), []byte{}, 0644))
	fatalIf(os.MkdirAll(filepath.Join(tmpdir, "zzz/bar/baz"), 0755))
	fatalIf(ioutil.WriteFile(filepath.Join(tmpdir, "zzz/bar/baz/zoo.jpg"), []byte{}, 0644))
	fatalIf(ioutil.WriteFile(filepath.Join(tmpdir, "zzz/bar/baz/joo.png"), []byte{}, 0644))
	fatalIf(os.MkdirAll(filepath.Join(tmpdir, "zzz/nar/{noo,x}"), 0755))
	fatalIf(ioutil.WriteFile(filepath.Join(tmpdir, "zzz/nar/{noo,x}/joo.png"), []byte{}, 0644))
	fatalIf(os.MkdirAll(filepath.Join(tmpdir, "zzz/nar/{界}"), 0755))

	curdir, err := os.Getwd()
	fatalIf(err)
	fatalIf(os.Chdir(tmpdir))

	return tmpdir, curdir
}

func TestGlob(t *testing.T) {
	tmpdir, savedCwd := setup()
	defer os.RemoveAll(tmpdir)
	defer os.Chdir(savedCwd)

	tmpdir = "."
	for _, test := range testGlobs {
		expected := make([]string, len(test.expected))
		for i, e := range test.expected {
			expected[i] = e
		}
		got, err := Glob(test.pattern)
		if err != nil {
			// A row with no expected error must not error: an empty want would
			// otherwise match any error through Contains and pass silently.
			if test.err == "" || !strings.Contains(err.Error(), test.err) {
				t.Errorf("%q: unexpected error: %v", test.pattern, err)
			}
			continue
		}
		if !check(expected, got) {
			t.Errorf(`zglob failed: pattern %q(%q): expected %v but got %v`, test.pattern, tmpdir, expected, got)
		}
	}
}

func TestGlobAbs(t *testing.T) {
	tmpdir, savedCwd := setup()
	defer os.RemoveAll(tmpdir)
	defer os.Chdir(savedCwd)

	for _, test := range testGlobs {
		pattern := toSlash(path.Join(tmpdir, test.pattern))
		expected := make([]string, len(test.expected))
		for i, e := range test.expected {
			expected[i] = filepath.ToSlash(filepath.Join(tmpdir, e))
		}
		got, err := Glob(pattern)
		if err != nil {
			// A row with no expected error must not error: an empty want would
			// otherwise match any error through Contains and pass silently.
			if test.err == "" || !strings.Contains(err.Error(), test.err) {
				t.Error(err)
			}
			continue
		}
		if !check(expected, got) {
			t.Errorf(`zglob failed: pattern %q(%q): expected %v but got %v`, pattern, tmpdir, expected, got)
		}
	}
}

func TestGlobCharacterClasses(t *testing.T) {
	tmpdir, savedCwd := setup()
	defer os.RemoveAll(tmpdir)
	defer os.Chdir(savedCwd)

	cases := []testZGlob{
		{`foo/b[a][r]`, []string{`foo/bar`}, ""},
		{`foo/ba[r-z]`, []string{`foo/bar`, `foo/baz`}, ""},
		{`[fh]oo/bar`, []string{`foo/bar`, `hoo/bar`}, ""},
		{`f[o]o/bar/baz.tx[t]`, []string{`foo/bar/baz.txt`}, ""},
		{`zzz/bar/ba[z]/zoo.jpg`, []string{`zzz/bar/baz/zoo.jpg`}, ""},
		{`zzz/bar/baz/[jz]oo.[jp][pn]g`, []string{`zzz/bar/baz/joo.png`, `zzz/bar/baz/zoo.jpg`}, ""},
		{`foo/b[c-z]`, []string{}, ""},
		{`foo/b[z-c]`, nil, "error parsing regexp"},
	}
	for _, test := range cases {
		for _, absolute := range []bool{false, true} {
			pattern := test.pattern
			expected := append([]string{}, test.expected...)
			if absolute {
				pattern = toSlash(filepath.Join(tmpdir, pattern))
				for i, name := range expected {
					expected[i] = filepath.ToSlash(filepath.Join(tmpdir, name))
				}
			}
			for _, globFn := range []struct {
				name string
				fn   func(string) ([]string, error)
			}{
				{"Glob", Glob},
				{"GlobFollowSymlinks", GlobFollowSymlinks},
			} {
				t.Run(globFn.name+"/"+pattern, func(t *testing.T) {
					got, err := globFn.fn(pattern)
					if test.err != "" {
						if err == nil || !strings.Contains(err.Error(), test.err) {
							t.Fatalf("got error %v, want %q", err, test.err)
						}
						return
					}
					if err != nil {
						t.Fatal(err)
					}
					if !check(got, expected) {
						t.Errorf("got %v, want %v", got, expected)
					}
				})
			}
			for _, name := range expected {
				matched, err := Match(pattern, name)
				if err != nil || !matched {
					t.Errorf("Match(%q, %q) = %v, %v", pattern, name, matched, err)
				}
			}
		}
	}
}

func TestMatchTrailingDoubleStar(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{`/**`, `/abc/def/123`, true},
		{`/**`, `/abc.txt`, true},
		{`/*`, `/abc.txt`, true},
		{`/*`, `/abc/def/123`, false},
		{`foo/**`, `foo/bar`, true},
		{`foo/**`, `foo/bar/baz`, true},
		{`foo/**`, "foo/bar\nbaz", true},
		{`foo/**/file`, "foo/bar\nbaz/file", true},
		{`foo/**/file`, "foo/bar\nbaz/other", false},
		{`foo/*`, "foo/bar\nbaz/file", false},
		{`foo/*`, `foo/bar/baz`, false},
		{`**`, `a/b/c.go`, true},
		{`**.go`, `c.go`, true},
		{`**.go`, `a/b/c.go`, false},
		{`foo**`, `foobar`, true},
		{`foo**`, `foobar/baz`, false},
	}
	for _, c := range cases {
		got, err := Match(c.pattern, c.name)
		if err != nil {
			t.Errorf("Match(%q, %q) error: %v", c.pattern, c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

func TestMatchCharacterClasses(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{`[ab]`, `a`, true},
		{`[ab]`, `b`, true},
		{`[ab]`, `c`, false},
		{`[a-z]`, `z`, true},
		{`*`, `a`, true},
		{`[ab]`, ``, false},
		{`*`, ``, false},
		{`*`, `.`, false},
		{`[ab]`, `aa`, false},
		{`[!ab]`, `a`, false},
		{`[!ab]`, `c`, true},
		{`[!ab]`, `!`, true},
		{`[^ab]`, `a`, false},
		{`[^ab]`, `c`, true},
		{`[!a-c]x`, `dx`, true},
		{`[!a-c]x`, `bx`, false},
		{`[ab][ab]`, `ab`, true},
		{`[ab]`, `a/b`, false},
		{`foo/[ab]`, `foo/a`, true},
		{`foo/[ab]`, `foo`, false},
		{`foo/*`, `foo`, false},
	}
	for _, c := range cases {
		got, err := Match(c.pattern, c.name)
		if err != nil {
			t.Errorf("Match(%q, %q) error: %v", c.pattern, c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

func TestMatch(t *testing.T) {
	for _, test := range testGlobs {
		for _, f := range test.expected {
			got, err := Match(test.pattern, f)
			if err != nil {
				t.Error(err)
				continue
			}
			if !got {
				t.Errorf("%q should match with %q", f, test.pattern)
			}
		}
	}
}

func TestMatchUnclosedBracket(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{`foo[ab`, `foo[ab`, true},
		{`foo[ab`, `fooaab`, false},
		{`foo[`, `foo[`, true},
		{`foo[`, `foo`, false},
		{`foo{a,b`, `foo{a,b`, true},
		{`foo{a,b`, `fooaa,b`, false},
		{`foo{`, `foo{`, true},
		{`foo!(a`, `foo!(a`, true},
		{`foo!(a`, `foobba`, false},
		{`{a,b}[`, `a[`, true},
		{`*[`, `foo[`, true},
	}
	for _, c := range cases {
		got, err := Match(c.pattern, c.name)
		if err != nil {
			t.Errorf("Match(%q, %q) error: %v", c.pattern, c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

func TestMatchTrailingEscape(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{`foo/*\{`, `foo/bar{`, true},
		{`foo/*\}`, `foo/bar}`, true},
		{`foo/*\}`, `foo/bar`, false},
	}
	if runtime.GOOS != "windows" {
		// Windows uses backslashes as path separators, except before braces.
		cases = append(cases, []struct {
			pattern, name string
			want          bool
		}{
			{`foo/a\*`, `foo/a*`, true},
			{`foo/a\*`, `foo/abc`, false},
			{`foo/\[ab\]`, `foo/[ab]`, true},
			{`foo/*\`, `foo/bar\`, true},
			{`foo/*\`, `foo/bar`, false},
		}...)
	}
	for _, c := range cases {
		got, err := Match(c.pattern, c.name)
		if err != nil || got != c.want {
			t.Errorf("Match(%q, %q) = %v, %v; want %v, nil", c.pattern, c.name, got, err, c.want)
		}
	}
}

func TestMatchEscapedNonLatin1(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("backslash is a path separator on Windows")
	}
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{`foo/\界`, `foo/界`, true},
		{`foo/\界x`, `foo/界x`, true},
		{`foo/\界`, `foo/u`, false},
		{`foo/\界`, `foo/4`, false},
	}
	for _, c := range cases {
		got, err := Match(c.pattern, c.name)
		if err != nil || got != c.want {
			t.Errorf("Match(%q, %q) = %v, %v; want %v, nil", c.pattern, c.name, got, err, c.want)
		}
	}
}

func TestMatchNegationNonLatin1(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{`foo/!(界)`, `foo/abc`, true},
		{`foo/!(界)`, `foo/界`, false},
		{`foo/!(界)`, `foo/u`, true},
	}
	for _, c := range cases {
		got, err := Match(c.pattern, c.name)
		if err != nil || got != c.want {
			t.Errorf("Match(%q, %q) = %v, %v; want %v, nil", c.pattern, c.name, got, err, c.want)
		}
	}
}

func TestFollowSymlinks(t *testing.T) {
	tmpdir, err := ioutil.TempDir("", "zglob")
	if err != nil {
		t.Fatal(err)
	}

	os.MkdirAll(filepath.Join(tmpdir, "foo"), 0755)
	ioutil.WriteFile(filepath.Join(tmpdir, "foo/baz.txt"), []byte{}, 0644)
	defer os.RemoveAll(tmpdir)

	err = os.Symlink(filepath.Join(tmpdir, "foo"), filepath.Join(tmpdir, "bar"))
	if err != nil {
		t.Skip(err.Error())
	}

	curdir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	err = os.Chdir(tmpdir)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(curdir)

	got, err := GlobFollowSymlinks("**/*")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"foo", "foo/baz.txt", "bar/baz.txt"}

	if !check(expected, got) {
		t.Errorf(`zglob failed: expected %v but got %v`, expected, got)
	}
}

func TestGlobError(t *testing.T) {
	tmpdir, err := ioutil.TempDir("", "zglob")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpdir)

	err = os.MkdirAll(filepath.Join(tmpdir, "foo"), 0222)
	if err != nil {
		t.Fatal(err)
	}

	curdir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	err = os.Chdir(tmpdir)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(curdir)

	got, err := Glob("**/*")
	if !errors.Is(err, os.ErrPermission) {
		t.Errorf(`zglob failed: expected %v but got %v`, os.ErrPermission, err)
	}
	if !check(nil, got) {
		t.Errorf(`zglob failed: expected %v but got %v`, nil, got)
	}
}

func BenchmarkGlob(b *testing.B) {
	tmpdir, savedCwd := setup()
	defer os.RemoveAll(tmpdir)
	defer os.Chdir(savedCwd)

	for i := 0; i < b.N; i++ {
		for _, test := range testGlobs {
			if test.err != "" {
				continue
			}
			got, err := Glob(test.pattern)
			if err != nil {
				b.Fatal(err)
			}
			if len(got) != len(test.expected) {
				b.Fatalf(`zglob failed: pattern %q: expected %v but got %v`, test.pattern, test.expected, got)
			}
		}
	}
}

func TestGlobOneCharacterDirectory(t *testing.T) {
	tmpdir := t.TempDir()
	for _, name := range []string{"x/y.txt", "xy/y.txt", "x/z.txt", "x/sub/y.txt", "x/y/z.txt", "x/q"} {
		p := filepath.Join(tmpdir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := ioutil.WriteFile(p, []byte{}, 0644); err != nil {
			t.Fatal(err)
		}
	}

	curdir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpdir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(curdir)

	// A pattern whose first component has no static prefix used to prune every
	// one-character top-level directory, so both `*` and `?` there returned
	// nothing.
	for _, test := range []struct {
		pattern  string
		expected []string
	}{
		{`*/y.txt`, []string{"x/y.txt", "xy/y.txt"}},
		{`?/y.txt`, []string{"x/y.txt"}},
		{`?/[xy]*`, []string{"x/y", "x/y.txt"}},
		{`?/?`, []string{"x/q", "x/y"}},
		{`?/?/*.txt`, []string{"x/y/z.txt"}},
		{`?/sub/y.txt`, []string{"x/sub/y.txt"}},
		{`??/y.txt`, []string{"xy/y.txt"}},
	} {
		got, err := Glob(test.pattern)
		if err != nil {
			t.Errorf("%q: unexpected error: %v", test.pattern, err)
			continue
		}
		if !check(got, test.expected) {
			t.Errorf("%q: expected %v but got %v", test.pattern, test.expected, got)
		}
	}
}

func TestGlobEscapedQuestionMark(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("backslash is a path separator on Windows")
	}
	tmpdir := t.TempDir()
	for _, name := range []string{"a?b.txt", "aXb.txt", "q?.txt", "qq.txt"} {
		if err := ioutil.WriteFile(filepath.Join(tmpdir, name), []byte{}, 0644); err != nil {
			t.Fatal(err)
		}
	}

	curdir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpdir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(curdir)

	// `?` is a wildcard, `\?` and `[?]` are the literal question mark.
	for _, test := range []struct {
		pattern  string
		expected []string
	}{
		{`a?b.txt`, []string{"a?b.txt", "aXb.txt"}},
		{`a\?b.txt`, []string{"a?b.txt"}},
		{`a[?]b.txt`, []string{"a?b.txt"}},
		{`q?.txt`, []string{"q?.txt", "qq.txt"}},
		{`q\?.txt`, []string{"q?.txt"}},
		{`q[?].txt`, []string{"q?.txt"}},
	} {
		got, err := Glob(test.pattern)
		if err != nil {
			t.Errorf("%q: unexpected error: %v", test.pattern, err)
			continue
		}
		if !check(got, test.expected) {
			t.Errorf("%q: expected %v but got %v", test.pattern, test.expected, got)
		}
	}
}

func TestMatchEscapeInCharacterClass(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("backslash is a path separator on Windows")
	}
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{`[\a]`, `a`, true},
		{`[\a]`, "\a", false},
		{`[\d]`, `d`, true},
		{`[\d]`, `1`, false},
		{`[\b]`, `b`, true},
		{`[x\]]`, `]`, true},
		{`[x\]]`, `x]`, false},
		{`[\]x]`, `x`, true},
		{`[!\a]`, `a`, false},
		{`[!\a]`, `b`, true},
		{`[\界]`, `界`, true},
	}
	for _, c := range cases {
		got, err := Match(c.pattern, c.name)
		if err != nil || got != c.want {
			t.Errorf("Match(%q, %q) = %v, %v; want %v, nil", c.pattern, c.name, got, err, c.want)
		}
	}
}
