package cell

import (
	"strings"
	"testing"
)

func TestSprigPrograms(t *testing.T) {
	// Every working example in this suite also has to compile to identical
	// instructions through the compiler written in Sprig.
	compiler := rewrittenCompiler(t)
	for _, tc := range []struct{ name, src, in, want string }{
		{"recursion", `
			fn even(n) { if n == 0 { return 1 } return odd(n-1) }
			fn main() { print(fact(6)); print(even(17)); print(odd(5)) }
			fn odd(n) { if n == 0 { return 0 } return even(n-1) }
			fn fact(n) { if n <= 1 { return 1 } return n * fact(n-1) }
		`, "", "720\n0\n1\n"},
		{"blocks", `
			fn main() {
				let i = 0; let x = 10
				while i < 4 {
					if i == 0 { let x = x+1; print(x) }
					else if i == 1 { x = x+2 }
					else { let x = i; print(x) }
					i = i+1
				}
				log(x)
				print(log(0))
			}
			fn log(x) { print(x) }
		`, "", "11\n2\n3\n12\n0\n0\n"},
		{"logic", `
			fn main() {
				print(9 || 1/0)
				print(0 && 1/0)
				print(0 || 2 && 3)
				print(1 || 0 && 0)
				print(1 && !1 || 1 && 0)
				print("" || "yes")
				print(2 >= 1 && 0 != 3 && 5 > 3 && 1 <= 1)
			}
		`, "", "1\n0\n1\n1\n0\n1\n1\n"},
		{"numbers", `
			fn main() {
				print(2 + 3 * 5 % 8)
				print(10 - 4 - 1)
				print(-(2+4) / 3)
				print(008)
				print(-9223372036854775808)
				print(9223372036854775807)
			}
		`, "", "9\n5\n-2\n8\n-9223372036854775808\n9223372036854775807\n"},
		{"text", `
			fn main() {
				// Strings include Unicode code points.
				let café = input()
				print(len(café))
				print(at(café, 1))
				print(ord(at(café, 0)))
				print("say \"hi\"\t\u2603")
				print("n=" + str(num(input()) + 1))
			}
		`, "A🌿\n41\n", "2\n🌿\n65\nsay \"hi\"\t☃\nn=42\n"},
		{"evaluation order", `
			fn main() { print(diff(input(), input())) }
			fn diff(a,b) { return num(a)-num(b) }
		`, "9\n2\n", "7\n"},
		{"dictionary and read", `
			fn main() {
				put("first", input())
				print(put("rest", read()))
				print(get("first") + get("rest"))
			}
		`, "one\ntwo\nthree", "two\nthree\nonetwo\nthree\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := Compile(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			matchCompiler(t, tc.src, executeGenome(t, compiler, tc.src))
			var out strings.Builder
			if err := Run(p, strings.NewReader(tc.in), &out); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tc.want {
				t.Fatalf("output = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSprigDiagnostics(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"", "missing fn main()"},
		{"fn main(a) {}", "no arguments"},
		{"fn main() {} fn main() {}", "duplicate function"},
		{"fn main() {} fn num(a) {}", "cannot redefine"},
		{"fn main() {} fn a(x, x) {}", "duplicate local"},
		{"fn main() {} fn a(x) { let x=2 }", "duplicate local"},
		{"fn main() { let x=x }", "unknown local"},
		{"fn main() { let if=1 }", "keyword"},
		{"fn main() { x=42 }", "unknown local"},
		{"fn main() { if 1 { let x=2 } print(x) }", "unknown local"},
		{"fn main() {\n foo()\n}", "2:2: unknown function"},
		{"fn main() { f() } fn f(n) {}", "expects 1"},
		{"fn main() { at(1) }", "expects 2"},
		{"fn main() { put(0) }", "expects 2"},
		{"fn main() { read(1) }", "expects 0"},
		{"fn main() { print(1 + ) }", "expected expression"},
		{"fn main() { print(9223372036854775808) }", "64-bit"},
		{"fn main() { print(-9223372036854775809) }", "64-bit"},
		{"fn main() { print(3x) }", "64-bit"},
		{`fn main() { print("\xff") }`, "UTF-8"},
		{`fn main() { print("\z") }`, "escape"},
		{"fn main() {", "end of file"},
		{"fn main() { return " + strings.Repeat("!", 500) + "1 }", "nesting"},
		{"fn main() { " + strings.Repeat("if 0 {} else ", 500) + "{} }", "nesting"},
		{strings.Repeat(" ", (1<<20)+1), "1 MiB"},
	} {
		_, err := Compile(tc.src)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Compile(%.70q) error = %v, want %q", tc.src, err, tc.want)
		}
	}
}

// Arbitrary input must produce a diagnostic or a valid program. Do not run
// the fuzzed program, which may contain a deliberately long-running loop.
func FuzzSprigCompile(f *testing.F) {
	for _, seed := range []string{
		`fn main() { print("hello") }`,
		`fn main() { if 2 && 3 { print(f(2)) } } fn f(a) { return a+1 }`,
		`fn main() { let x=0 while x<3 { x=x+1 } }`,
		`fn main() { /*`,
		"fn main() {\xff}",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if p, err := Compile(src); err == nil {
			if err := Validate(p); err != nil {
				t.Fatal(err)
			}
		}
	})
}
