package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

const goMod = "module example.com/m\n\ngo 1.26\n"

// lint runs the syntactic rules over an in-memory module. Nothing is type-checked, so the
// map-range rule cannot fire here; type-aware tests use lintDisk.
func lint(t *testing.T, files map[string]string) []Finding {
	t.Helper()
	fsys := fstest.MapFS{"go.mod": {Data: []byte(goMod)}}
	for rel, content := range files {
		fsys[rel] = &fstest.MapFile{Data: []byte(content)}
	}
	findings, err := Lint(fsys, "")
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

// writeModule writes files plus a go.mod into a temp dir on disk.
func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if _, ok := files["go.mod"]; !ok {
		files["go.mod"] = goMod
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// lintDisk is the INTEGRATION path: the module is on disk and type-checked, with the current
// directory somewhere unrelated so that nothing may depend on it.
func lintDisk(t *testing.T, files map[string]string) []Finding {
	t.Helper()
	root := writeModule(t, files)
	t.Chdir(t.TempDir())
	findings, err := Lint(os.DirFS(root), root)
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func wantRule(t *testing.T, findings []Finding, rule string) {
	t.Helper()
	for _, f := range findings {
		if f.Rule == rule {
			return
		}
	}
	t.Fatalf("want a %q finding, got %v", rule, findings)
}

func pattern(body string) map[string]string {
	return map[string]string{"patterns/x/main.go": "package main\n\n" + body}
}

func TestCleanModulePasses(t *testing.T) {
	files := pattern("func main() {\n\tfor _, v := range []int{1, 2} {\n\t\t_ = v\n\t}\n}\n")
	if got := lint(t, files); len(got) != 0 {
		t.Fatalf("want no findings, got %v", got)
	}
}

func TestNoSimOrPatternsPasses(t *testing.T) {
	if got := lint(t, map[string]string{"cmd/a/main.go": "package main\n\nfunc main() {}\n"}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestGoStatement(t *testing.T) {
	wantRule(t, lint(t, pattern("func main() {\n\tgo func() {}()\n}\n")), "concurrency")
}

func TestChannelTypeSendReceiveSelect(t *testing.T) {
	cases := map[string]string{
		"type":    "var c chan int\n\nfunc main() {}\n",
		"send":    "func f(c chan<- int) { c <- 1 }\n\nfunc main() {}\n",
		"receive": "func f(c <-chan int) int { return <-c }\n\nfunc main() {}\n",
		"select":  "func f() { select {} }\n\nfunc main() {}\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) { wantRule(t, lint(t, pattern(body)), "concurrency") })
	}
}

func TestImportsOutsideTheAllowlistRejected(t *testing.T) {
	for _, imp := range []string{"sync", "sync/atomic", "time", "context", "math/rand", "crypto/rand",
		"hash/maphash", "net", "net/http", "os/exec", "math", "io", "bufio", "log", "html/template", "testing"} {
		t.Run(imp, func(t *testing.T) {
			files := pattern("import _ \"" + imp + "\"\n\nfunc main() {}\n")
			wantRule(t, lint(t, files), "import")
		})
	}
}

func TestRandV2OnlyInSimRng(t *testing.T) {
	src := "package sim\n\nimport _ \"math/rand/v2\"\n"
	wantRule(t, lint(t, map[string]string{"sim/other.go": src}), "import")
	if got := lint(t, map[string]string{"sim/rng.go": src}); len(got) != 0 {
		t.Fatalf("rng.go should pass, got %v", got)
	}
}

func TestOsOnlyInMain(t *testing.T) {
	wantRule(t, lint(t, map[string]string{"sim/a.go": "package sim\n\nimport _ \"os\"\n"}), "import")
	files := map[string]string{"patterns/x/main.go": "package main\n\nimport _ \"os\"\n\nfunc main() {}\n"}
	if got := lint(t, files); len(got) != 0 {
		t.Fatalf("main.go should pass, got %v", got)
	}
}

func TestFloats(t *testing.T) {
	wantRule(t, lint(t, pattern("var x float64\n\nfunc main() {}\n")), "float")
	wantRule(t, lint(t, pattern("var x float32\n\nfunc main() {}\n")), "float")
	wantRule(t, lint(t, pattern("var x = 1.5\n\nfunc main() {}\n")), "float")
}

const mapRange = "func f(m map[string]int) {\n\tfor range m {\n\t}\n}\n"

func TestMapRangeRejected(t *testing.T) {
	wantRule(t, lintDisk(t, pattern(mapRange+"\nfunc main() {}\n")), "map-range")
}

func TestMapRangeAllowedInSimSortedKeys(t *testing.T) {
	src := "package sim\n\nfunc SortedKeys(m map[string]int) []string {\n\tvar out []string\n\tfor k := range m {\n\t\tout = append(out, k)\n\t}\n\treturn out\n}\n"
	if got := lintDisk(t, map[string]string{"sim/keys.go": src}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	other := "package sim\n\nfunc Other(m map[string]int) {\n\tfor range m {\n\t}\n}\n"
	wantRule(t, lintDisk(t, map[string]string{"sim/keys.go": other}), "map-range")
}

func TestSortedKeysOutsideSimIsNotExempt(t *testing.T) {
	src := "package main\n\nfunc SortedKeys(m map[string]int) {\n\tfor range m {\n\t}\n}\n\nfunc main() {}\n"
	wantRule(t, lintDisk(t, map[string]string{"patterns/x/main.go": src}), "map-range")
}

func TestSliceRangePassesAnywhere(t *testing.T) {
	src := "package sim\n\nfunc F(s []int) {\n\tfor range s {\n\t}\n}\n"
	if got := lintDisk(t, map[string]string{"sim/a.go": src}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestComplexityEveryPackage(t *testing.T) {
	body := "package main\n\nfunc big(x int) {\n" + strings.Repeat("\tif x > 0 {\n\t}\n", 25) + "}\n\nfunc main() {}\n"
	wantRule(t, lint(t, map[string]string{"cmd/other/main.go": body}), "complexity")
	ok := "package main\n\nfunc big(x int) {\n" + strings.Repeat("\tif x > 0 {\n\t}\n", 24) + "}\n\nfunc main() {}\n"
	if got := lint(t, map[string]string{"cmd/other/main.go": ok}); len(got) != 0 {
		t.Fatalf("24 ifs is 25 points, got %v", got)
	}
}

func TestComplexityCountsBoolOpsAndCases(t *testing.T) {
	src := "package main\n\nfunc f(x int) bool {\n\tswitch x {\n" + strings.Repeat("\tcase 1:\n", 26) + "\tdefault:\n\t}\n\treturn x > 1 && x < 5\n}\n\nfunc main() {}\n"
	wantRule(t, lint(t, map[string]string{"a/main.go": src}), "complexity")
}

func TestFindingFormat(t *testing.T) {
	got := lint(t, pattern("func main() {\n\tgo func() {}()\n}\n"))
	if len(got) == 0 || got[0].String() != "patterns/x/main.go:4: concurrency: go statement" {
		t.Fatalf("got %v", got)
	}
}

func TestMapRangeAcrossPackagesWithOtherCwd(t *testing.T) {
	files := map[string]string{
		"sim/m.go":           "package sim\n\nfunc M() map[string]int { return nil }\n",
		"patterns/x/main.go": "package main\n\nimport \"example.com/m/sim\"\n\nfunc main() {\n\tfor range sim.M() {\n\t}\n}\n",
	}
	wantRule(t, lintDisk(t, files), "map-range")
}

func TestTypeErrorIsAFinding(t *testing.T) {
	src := "package main\n\nimport \"example.com/m/nope\"\n\nfunc main() { nope.F() }\n"
	wantRule(t, lintDisk(t, map[string]string{"patterns/x/main.go": src}), "typecheck")
	wantRule(t, lintDisk(t, pattern("func main() { var x int = \"s\" }\n")), "typecheck")
}

func TestBannedPackagesMapsReflectUnsafeRuntime(t *testing.T) {
	for _, imp := range []string{"maps", "reflect", "unsafe", "runtime"} {
		t.Run(imp, func(t *testing.T) {
			wantRule(t, lint(t, pattern("import _ \""+imp+"\"\n\nfunc main() {}\n")), "import")
		})
	}
}

func TestMapsKeysRejected(t *testing.T) {
	src := "import \"maps\"\n\nfunc f(m map[string]int) {\n\tfor range maps.Keys(m) {\n\t}\n}\n\nfunc main() {}\n"
	wantRule(t, lintDisk(t, pattern(src)), "import")
}

func TestMapsAllowedOnlyInFileDefiningSortedKeys(t *testing.T) {
	keys := "package sim\n\nimport (\n\t\"maps\"\n\t\"slices\"\n)\n\nfunc SortedKeys(m map[string]int) []string {\n\treturn slices.Sorted(maps.Keys(m))\n}\n"
	if got := lintDisk(t, map[string]string{"sim/keys.go": keys}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	other := "package sim\n\nimport _ \"maps\"\n"
	wantRule(t, lintDisk(t, map[string]string{"sim/keys.go": keys, "sim/other.go": other}), "import")
}

func TestGenericMapTypeParameterRange(t *testing.T) {
	cases := map[string]string{
		"inline": "func F[M ~map[string]int](m M) {\n\tfor range m {\n\t}\n}\n\nfunc main() {}\n",
		"named":  "type Maps interface{ ~map[string]int | ~map[int]int }\n\nfunc F[M Maps](m M) {\n\tfor range m {\n\t}\n}\n\nfunc main() {}\n",
		"nested": "type Maps interface{ ~map[string]int }\n\ntype More interface{ Maps }\n\nfunc F[M More](m M) {\n\tfor range m {\n\t}\n}\n\nfunc main() {}\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) { wantRule(t, lintDisk(t, pattern(body)), "map-range") })
	}
	slice := "func F[S ~[]int](s S) {\n\tfor range s {\n\t}\n}\n\nfunc main() {}\n"
	if got := lintDisk(t, pattern(slice)); len(got) != 0 {
		t.Fatalf("slice type parameter: got %v", got)
	}
}

func TestAllowlistedImportsPass(t *testing.T) {
	imps := []string{"fmt", "errors", "sort", "slices", "strings", "strconv", "bytes", "cmp", "container/heap",
		"encoding/json", "encoding/binary", "hash/fnv", "crypto/sha256", "math/bits"}
	var src strings.Builder
	src.WriteString("package main\n\nimport (\n")
	for _, imp := range imps {
		src.WriteString("\t_ \"" + imp + "\"\n")
	}
	src.WriteString(")\n\nfunc main() {}\n")
	if got := lint(t, map[string]string{"patterns/x/main.go": src.String()}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestImportMessageNamesThePackage(t *testing.T) {
	got := lint(t, pattern("import _ \"io\"\n\nfunc main() {}\n"))
	if len(got) != 1 || !strings.Contains(got[0].Message, `"io"`) {
		t.Fatalf("got %v", got)
	}
}

func TestTestingAllowedOnlyInTestFiles(t *testing.T) {
	files := map[string]string{"patterns/x/main.go": "package main\n\nfunc main() {}\n",
		"patterns/x/main_test.go": "package main\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {}\n"}
	if got := lint(t, files); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestFlagAndOsAllowedInTestFilesOnly(t *testing.T) {
	test := map[string]string{"sim/a.go": "package sim\n",
		"sim/a_test.go": "package sim\n\nimport (\n\t_ \"flag\"\n\t_ \"os\"\n)\n"}
	if got := lint(t, test); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	prod := map[string]string{"sim/a.go": "package sim\n\nimport _ \"flag\"\n"}
	wantRule(t, lint(t, prod), "import")
}

func TestModuleLocalImportsPass(t *testing.T) {
	files := map[string]string{
		"sim/a.go":           "package sim\n",
		"patterns/x/main.go": "package main\n\nimport _ \"example.com/m/sim\"\n\nfunc main() {}\n",
	}
	if got := lint(t, files); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	other := map[string]string{"patterns/x/main.go": "package main\n\nimport _ \"example.org/other/sim\"\n\nfunc main() {}\n"}
	wantRule(t, lint(t, other), "import")
}

func TestMapsOnlyInSimKeysGoAndOnlyInsideSortedKeys(t *testing.T) {
	good := "package sim\n\nimport (\n\t\"maps\"\n\t\"slices\"\n)\n\nfunc SortedKeys(m map[string]int) []string {\n\treturn slices.Sorted(maps.Keys(m))\n}\n"
	if got := lintDisk(t, map[string]string{"sim/keys.go": good}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	// a maps selector in another function of keys.go
	bad := good + "\nfunc Other(m map[string]int) int {\n\treturn len(slices.Collect(maps.Keys(m)))\n}\n"
	wantRule(t, lintDisk(t, map[string]string{"sim/keys.go": bad}), "import")
	// the same code in a different file name of sim/
	wantRule(t, lint(t, map[string]string{"sim/helpers.go": good}), "import")
	// a package named sim in a directory other than sim/
	wantRule(t, lint(t, map[string]string{"patterns/sim/keys.go": good}), "import")
}

func TestSortedKeysExemptionIsTheSimDirectoryOnly(t *testing.T) {
	src := "package sim\n\nfunc SortedKeys(m map[string]int) {\n\tfor range m {\n\t}\n}\n"
	wantRule(t, lintDisk(t, map[string]string{"patterns/sim/keys.go": src}), "map-range")
}

func TestFloatByType(t *testing.T) {
	src := "import \"strconv\"\n\nfunc f() {\n\t_, _ = strconv.ParseFloat(\"1\", 64)\n}\n\nfunc main() {}\n"
	wantRule(t, lintDisk(t, pattern(src)), "float")
	complexSrc := "func f() {\n\tvar c = complex(1, 2)\n\t_ = c\n}\n\nfunc main() {}\n"
	wantRule(t, lintDisk(t, pattern(complexSrc)), "float")
	named := "type Rate float64\n\nfunc f(r Rate) {\n\t_ = r\n}\n\nfunc main() {}\n"
	wantRule(t, lintDisk(t, pattern(named)), "float")
}

func TestIntegerExpressionsAreNotFloats(t *testing.T) {
	src := "import \"strconv\"\n\nfunc f() (int, error) {\n\treturn strconv.Atoi(\"1\")\n}\n\nfunc main() {}\n"
	if got := lintDisk(t, pattern(src)); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestIgnoredAndOtherPlatformFilesDoNotCauseRedeclaration(t *testing.T) {
	files := map[string]string{
		"patterns/x/main.go":        "package main\n\nfunc main() {}\n",
		"patterns/x/gen.go":         "//go:build ignore\n\npackage main\n\nfunc main() {}\n",
		"patterns/x/other_plan9.go": "package main\n\nfunc main() {}\n",
	}
	if got := lintDisk(t, files); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestModuleLineWithTrailingComment(t *testing.T) {
	files := map[string]string{
		"go.mod":             "module example.com/m // the module\n\ngo 1.26\n",
		"sim/m.go":           "package sim\n\nfunc M() map[string]int { return nil }\n",
		"patterns/x/main.go": "package main\n\nimport \"example.com/m/sim\"\n\nfunc main() {\n\tfor range sim.M() {\n\t}\n}\n",
	}
	wantRule(t, lintDisk(t, files), "map-range")
}
