package main

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func jestRun(milliseconds int, failing string) []byte {
	var b strings.Builder
	b.WriteString("> shop@1.0.0 test\n> jest\n\n")
	for i := range 60 {
		name := fmt.Sprintf("src/module-%02d.test.js", i)
		if name == failing {
			fmt.Fprintf(&b, "FAIL %s\n  ● totals › adds tax\n\n    Expected: 5\n    Received: %s\n\n      at src/total.js:14:9\n\n", name, "-1")
			continue
		}
		fmt.Fprintf(&b, "PASS %s (%d ms)\n", name, milliseconds+i)
		if i%10 == 0 {
			b.WriteString("  ● Console\n\n    console.warn\n      no database configured\n\n      at src/store.js:3:1\n\n")
		}
	}
	failed := 0
	if failing != "" {
		failed = 1
	}
	fmt.Fprintf(&b, "\nTests:       %d failed, %d passed, 480 total\nTime:        %d.2 s\n", failed, 480-failed, milliseconds)
	return []byte(b.String())
}

// Feed one run through a stream in small, uneven writes.
func rerunView(t *testing.T, raw, last, green []byte, code, prior int) (*rerunStream, string) {
	t.Helper()
	var out bytes.Buffer
	s := newRerunStream(&out, last, green)
	for rest := raw; len(rest) > 0; {
		n := min(len(rest), 37)
		if _, err := s.Write(rest[:n]); err != nil {
			t.Fatal(err)
		}
		rest = rest[n:]
	}
	s.finish(code, rerunBaseline{exit: prior, recorded: true})
	return s, out.String()
}

func TestRerunSequence(t *testing.T) {
	snapshotTestEnv(t)
	const bad = "src/module-20.test.js"
	first := jestRun(3, "")
	failed, again, fixed := jestRun(4, bad), jestRun(5, bad), jestRun(6, "")
	for _, step := range []struct {
		name             string
		raw, last, green []byte
		code, prior      int
		want             []string
		limit            int
	}{
		{"unchanged pass", jestRun(9, ""), first, first, 0, 0, []string{"480 passed, 480 total", "exit 0, same as before"}, 500},
		{"new failure", failed, first, first, 1, 0, []string{"FAIL " + bad, "● totals › adds tax", "Expected: 5", "Received: -1", "at src/total.js:14:9", "1 failed"}, 900},
		{"same failure", again, failed, first, 1, 1, []string{"FAIL " + bad, "● totals › adds tax", "Received: -1", "at src/total.js:14:9", "exit 1, same as before"}, 900},
		{"fixed", fixed, again, first, 0, 1, []string{"480 passed, 480 total", "exit 0, was 1"}, 500},
	} {
		t.Run(step.name, func(t *testing.T) {
			_, view := rerunView(t, step.raw, step.last, step.green, step.code, step.prior)
			for _, want := range step.want {
				if !strings.Contains(view, want) {
					t.Fatalf("view is missing %q:\n%s", want, view)
				}
			}
			if footer := strings.Index(view, "[Lodecut rerun:"); footer < 0 || footer > step.limit {
				t.Fatalf("view is not short: %d bytes before the footer\n%s", footer, view)
			}
			restored, err := runRecall([]string{"recall", nativeHintID(t, view), "--full"})
			if err != nil || !bytes.Equal(restored, step.raw) {
				t.Fatalf("recall is not exact: %v", err)
			}
		})
	}
}

// Without a passing run, only passing lines may be hidden.
func TestRerunWithoutPassingBaseline(t *testing.T) {
	snapshotTestEnv(t)
	const bad = "src/module-20.test.js"
	_, view := rerunView(t, jestRun(4, bad), jestRun(3, bad), nil, 1, 1)
	if strings.Count(view, "no database configured") != 5 || !strings.Contains(view, "Received: -1") || strings.Contains(view, "PASS src/module-01") {
		t.Fatalf("unexpected view:\n%s", view)
	}
}

// A failure marker is never hidden, and details that look like ordinary
// output of the passing run stay visible beneath it.
func TestRerunFailureDetailsStayTogether(t *testing.T) {
	snapshotTestEnv(t)
	noise := "    loading fixture\n    opening store\n    closing store\n    done\n    really done\n"
	passes := strings.Repeat("ok  \texample.com/a\t0.01s\n", 60)
	green := []byte(passes + noise + "--- FAIL: printed by a passing run\n" + noise)
	raw := []byte(passes + "--- FAIL: printed by a passing run\n" + noise + "--- FAIL: TestNew (0.00s)\n" + noise)
	_, view := rerunView(t, raw, green, green, 1, 0)
	if !strings.Contains(view, "--- FAIL: printed by a passing run\n"+noise+"--- FAIL: TestNew (0.00s)\n"+noise) {
		t.Fatalf("failure details were hidden:\n%s", view)
	}
}

// Every line is either visible or hidden for a stated reason, and the reason
// holds: an earlier run printed it at least as often.
func TestRerunAccountsForEveryLine(t *testing.T) {
	snapshotTestEnv(t)
	pool := []string{"PASS a", "PASS b (3 ms)", "✓ one 12ms", "ok 3 - tap", "  ---", "  duration_ms: 1.5", "  ...", "FAIL a", "not ok 4 - tap",
		"  ● suite › test", "plain", "plain two", "", "    at file.js:1:2", "Tests: 1 failed, 2 passed", "12:30:01 INFO ready", "x", "Error: boom"}
	r := rand.New(rand.NewSource(1))
	make1 := func() []byte {
		var b strings.Builder
		for range 300 {
			b.WriteString(pool[r.Intn(len(pool))] + "\n")
		}
		return []byte(b.String())
	}
	printed := func(index rerunLines, text string) (n int) {
		for key, times := range index.other {
			if key[strings.LastIndexByte(key, 1)+1:] == text {
				n += times
			}
		}
		return n
	}
	marker := regexp.MustCompile(`^\[(?:\d+ unchanged lines|x(\d+))\]$`)
	for range 60 {
		raw, last, green := make1(), make1(), make1()
		s, view := rerunView(t, raw, last, green, 1, 1)
		counts := map[string]int{}
		view, _, _ = strings.Cut(view, "[Lodecut rerun:")
		previous := ""
		for _, line := range strings.Split(strings.TrimSuffix(view, "\n"), "\n") {
			if match := marker.FindStringSubmatch(line); match != nil {
				var n int
				if fmt.Sscan(match[1], &n); n > 0 {
					counts[previous] += n - 1
				}
				continue
			}
			counts[line]++
			previous = line
		}
		lastIndex, greenIndex, hidOther := indexRerun(last), indexRerun(green), map[string]int{}
		for _, data := range s.hidden {
			line := strings.TrimSuffix(string(data), "\n")
			counts[line]++
			switch kind, text := classifyRerun(data, true); kind {
			case rerunPass:
				if lastIndex.pass[text]+greenIndex.pass[text] == 0 {
					t.Fatalf("hid new passing line %q", line)
				}
			case rerunOther:
				if hidOther[text]++; hidOther[text] > printed(lastIndex, text)+printed(greenIndex, text) {
					t.Fatalf("hid %q more often than an earlier run printed it", line)
				}
				if printed(greenIndex, text) == 0 && !noiseLine.MatchString(strings.TrimSpace(line)) {
					t.Fatalf("hid a detail of a repeated failure: %q", line)
				}
			default:
				t.Fatalf("hid a failure or total: %q", line)
			}
		}
		for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
			counts[line]--
		}
		for line, n := range counts {
			if n != 0 {
				t.Fatalf("line %q is off by %d", line, n)
			}
		}
	}
}

// Cases an independent review found, with output shaped like the real runners.
func TestRerunRunnerFormats(t *testing.T) {
	snapshotTestEnv(t)
	passes := strings.Repeat("ok  \texample.com/shop/some/long/package/name\t0.01s\n", 60)
	dots := strings.Repeat("=", 20)
	pytest := passes + dots + " FAILURES " + dots + "\n--- Captured stdout call ---\n✓ login as admin\n✓ open the billing page\nE   assert 0\n" + dots + " 1 failed in 0.1s " + dots + "\n"
	table := func(prefix string) string {
		return passes + "=== RUN   TestTable/case_07\n=== RUN   TestTable/case_08\n" + prefix + "--- PASS: TestTable/case_08 (0.00s)\n"
	}
	for _, step := range []struct {
		name, last, green, raw string
		want, never            []string
	}{
		{"captured output in a failure section", pytest, "", pytest, []string{"✓ login as admin\n✓ open the billing page\nE   assert 0"}, nil},
		{"go message keeps its test name", table(""), table(""), table("=== CONT  TestTable/case_07\n    a_test.go:11: got 0, want 1\n"),
			[]string{"=== CONT  TestTable/case_07\n    a_test.go:11: got 0, want 1\n"}, nil},
		{"go message under a hidden header", table(""), table(""), passes + "=== RUN   TestTable/case_07\n    a_test.go:11: got 0, want 1\n--- FAIL: TestTable/case_07 (0.00s)\n",
			[]string{"[60 unchanged lines]\n=== RUN   TestTable/case_07\n    a_test.go:11: got 0, want 1\n"}, nil},
		{"duration inside a pytest name", passes + "t.py::test_waits[5ms] PASSED [ 50%]\n", "", passes + "t.py::test_waits[9000ms] PASSED [ 51%]\n",
			[]string{"test_waits[9000ms] PASSED", "no pass line this time (1): t.py::test_waits[5ms] PASSED]"}, nil},
		{"duration inside a Jest name", passes + "✓ gives up after 10 ms (3 ms)\n", "", passes + "✓ gives up after 30000 ms (3 ms)\n", []string{"✓ gives up after 30000 ms"}, nil},
		{"go coverage and changed test counts", passes + "ok  \tp/a\t0.020s\tcoverage: 80.0% of statements\ntest_a.py ......\n ✓ a.test.ts (3 tests) 12ms\n", "",
			passes + "ok  \tp/a\t0.031s\tcoverage: 80.0% of statements\ntest_a.py .......\n ✓ a.test.ts (4 tests) 9ms\n", []string{"test_a.py .......\n", "(4 tests)"}, []string{"no pass line this time", "coverage: 80"}},
		{"unchanged totals", "", passes + "test result: ok. 30 passed; 0 failed; finished in 0.01s\nTOTAL    240   24   90%\npackages/api test:  Tests  124 passed (124)\nPassed: 31\n",
			passes + "test result: ok. 30 passed; 0 failed; finished in 0.02s\nTOTAL    240   24   90%\npackages/api test:  Tests  124 passed (124)\nPassed: 31\n",
			[]string{"30 passed; 0 failed", "TOTAL    240", "Tests  124 passed", "Passed: 31"}, nil},
	} {
		t.Run(step.name, func(t *testing.T) {
			_, view := rerunView(t, []byte(step.raw), []byte(step.last), []byte(step.green), 1, 1)
			if !strings.Contains(view, "unchanged lines]") {
				t.Fatal("nothing was hidden")
			}
			for _, want := range step.want {
				if !strings.Contains(view, want) {
					t.Fatalf("view is missing %q:\n%s", want, view)
				}
			}
			for _, never := range step.never {
				if strings.Contains(view, never) {
					t.Fatalf("view contains %q:\n%s", never, view)
				}
			}
		})
	}
}

// The same failure twice in a row. Each line of the message must survive, no
// matter how it is worded; a review found many wordings that a list missed.
func TestRepeatedFailuresKeepTheirMessage(t *testing.T) {
	snapshotTestEnv(t)
	passes := strings.Repeat("ok  \texample.com/shop/some/long/package/name\t0.01s\n", 60)
	for name, failure := range map[string]string{
		"unittest":           "FAIL: test_price\nTraceback (most recent call last):\n  File \"/p/test_a.py\", line 9, in test_price\n    price(-1)\n  File \"/p/a.py\", line 4, in price\n    raise ValueError(text)\nValueError: price must be positive\n",
		"phpunit":            "1) CartTest::testTotal\nFailed asserting that two strings are equal.\n--- Expected\n+++ Actual\n@@ @@\n-'Total due 5.00'\n+'Total due -1.00'\n",
		"nunit":              "  Failed Total [4 ms]\n  Assert.That(total, Is.EqualTo(5))\n  Expected: 5\n  But was:  -1\n",
		"assertj":            "FAILED\n Expecting:\n  <[1, 2]>\n to contain:\n  <[3]>\n but could not find:\n  <[3]>\n",
		"testify":            "--- FAIL: TestEU (0.00s)\n        Error Trace:\ta_test.go:9\n        Messages:   \ttotal for the EU cart\n        second line of it\n",
		"cargo":              "FAILED\n3 |     take(cart);\n  |          ---- value moved here\n4 |     use_it(cart);\n  |            ^^^^ value borrowed here after move\n",
		"own vendor folder":  "# example.com/shop/internal/vendor\ninternal/vendor/service.go:42:9: undefined: LoadVendor\n../vendor/json/json.c:88:14: error: use of undeclared identifier\n",
		"own gems folder":    "Failures:\n  1) Proration\n     # ./gems/billing/lib/billing/proration.rb:31:in `amount'\n",
		"own Lib folder":     "ERROR: test_total\n  File \"C:\\work\\shop\\Lib\\calc.py\", line 12, in total\nTypeError: bad operand\n",
		"address in message": "FAIL a\n  GET http://localhost:3000/api/vendor/7 -> relation does not exist\n  (node:17) UnhandledPromiseRejectionWarning: connect ECONNREFUSED 10.0.0.5:5432\n",
		"broken package":     "FAIL a\n/repo/node_modules/@acme/dates/index.js:1\nexport { parse }\n^^^^^^\nSyntaxError: Unexpected token 'export'\n",
		"insta":              "FAIL a\n    2     2 │ Customer: Ada\n    3       │-Subtotal: 100.00\n          3 │+Subtotal: 10.00\n    > 4 │ pointer\n",
		"Biome":              "FAIL a\n    1 1 │   const a = 1\n    2   │ - var total = 5\n      2 │ + const total = 5\n",
		"numbered results":   "FAIL a\n  1 | refunded | -10.00\n  2 | settled  |  12.00\n",
		"should have PASSED": "FAIL a\n  Order::status after settle was FAILED, expected PASSED\n  balance > 0 and status should have been PASSED\nRunning migration_0042_orders.sql\n",
		"own python folder":  "ERROR: x\n  File \"/repo/lib/a.py\", line 1, in f\n  File \"/repo/services/python3.12/app/tax.py\", line 99, in g\nTypeError: bad\n",
		"want PASSED":        "=== RUN   TestSettle\n    settle_test.go:42: status = FAILED, want PASSED\n--- FAIL: TestSettle (0.00s)\n",
		"two tests":          "______ test_total[1-2] ______\nE   assert -1 == 3\n______ test_total[7-9] ______\nE   assert -2 == 16\n",
	} {
		t.Run(name, func(t *testing.T) {
			raw := []byte(passes + "FAILED one\n" + failure + strings.Repeat("  12 | some source line of the test file\n", 9))
			_, view := rerunView(t, raw, raw, nil, 1, 1)
			for _, line := range strings.Split(strings.TrimSpace(failure), "\n") {
				if !noiseLine.MatchString(strings.TrimSpace(line)) && !strings.Contains(view, line) {
					t.Errorf("lost %q", line)
				}
			}
			if !strings.Contains(view, "same as before") {
				t.Errorf("view:\n%s", view)
			}
		})
	}
	run := func(last, now string) string {
		_, view := rerunView(t, []byte(passes+now), []byte(passes+last), nil, 1, 1)
		return view
	}
	if view := run("a.ts(3,7): error TS2304: x\nb.ts(1,1): error TS2322: y\n", "b.ts(1,1): error TS2322: y\n"); strings.Contains(view, "same as before") || !strings.Contains(view, "1 failure lines of the last run are gone") {
		t.Errorf("a fixed compile error went unmentioned:\n%s", view)
	}
	// The error that moved up is not a new one, and one whose text changed did not go away.
	if view := run("a.ts(3,7): error TS2304: x\nb.ts(1,1): error TS2322: y\nc.ts(2,2): error TS2322: z\n", "c.ts(2,2): error TS2322: z\n"); !strings.Contains(view, "2 failure lines of the last run are gone") {
		t.Errorf("two fixed compile errors went unmentioned:\n%s", view)
	}
	if view := run("a.ts(3,7): error TS2304: x\nb.ts(1,1): error TS2322: y\n", "a.ts(4,7): error TS2304: x\nb.ts(1,1): error TS2322: y\n"); strings.Contains(view, "are gone") {
		t.Errorf("a moved compile error was taken for progress:\n%s", view)
	}
	if view := run("--- FAIL: TestA (0.00s)\nFAIL\tshop\t0.012s\n", "--- FAIL: TestA (0.01s)\nFAIL\tshop\t0.013s\n"); !strings.Contains(view, "same as before") {
		t.Errorf("a changed duration was taken for progress:\n%s", view)
	}
	if view := run("[job] cutoff is 17:00:00\n", "[job] cutoff is 23:00:00\n"); !strings.Contains(view, "23:00:00") {
		t.Errorf("a changed value was taken for a timestamp:\n%s", view)
	}
	if view := run("  17:00:00\n", "  23:00:00\n"); !strings.Contains(view, "23:00:00") {
		t.Errorf("a clock value on its own line was hidden:\n%s", view)
	}
	if view := run("Tests: 3 failed, 9 passed\nTime: 3 s\n", "Tests: 7 failed, 5 passed\nTime: 4 s\n"); strings.Contains(view, "same as before") {
		t.Errorf("other totals, same verdict:\n%s", view)
	}
	if view := run("Tests: 3 failed, 9 passed\nTime: 3.1 s, estimated 4 s\n", "Tests: 3 failed, 9 passed\nTime: 4 s\n"); !strings.Contains(view, "same as before") {
		t.Errorf("only the time changed:\n%s", view)
	}
	if view := run("E   assert 1 == 2\nE   assert 1 == 2\n", "E   assert 1 == 2\n"); strings.Contains(view, "same as before") {
		t.Errorf("one of two equal failures is gone:\n%s", view)
	}
	if view := run("error: connect ECONNREFUSED 127.0.0.1:53211\n", "error: connect ECONNREFUSED 127.0.0.1:53999\n"); strings.Contains(view, "are gone") {
		t.Errorf("another port was taken for progress:\n%s", view)
	}
	if view := run("=== RUN   TestCrash\nFAIL\tshop\t0.1s\n", "=== RUN   TestCrash\nFAIL\tshop\t0.1s\n"); !strings.Contains(view, "TestCrash") {
		t.Errorf("the crashed test is not named:\n%s", view)
	}
	if view := run(strings.Repeat("✓ cart > pays\n", 9)+"✓ cart › adds\n", strings.Repeat("✓ cart > pays\n", 9)+"✗ cart › adds tax to the total\n"); !strings.Contains(view, "no pass line this time (1): ✓ cart › adds]") {
		t.Errorf("a vanished test was taken for a longer one:\n%s", view)
	}
	var tests string
	for i := range 20 {
		tests += fmt.Sprintf("test cart::case_%02d ... ok\n", i)
	}
	if view := run(tests+"test token::refresh ... ok\n", tests+"thread 'token::refreshed' has overflowed its stack\n"); !strings.Contains(view, "no pass line this time (1): test token::refresh ... ok") {
		t.Errorf("a test that vanished went unmentioned:\n%s", view)
	}
	// One of two failures is fixed: not the same as before.
	last := []byte(passes + "FAIL cart\nFAIL email\n")
	if _, view := rerunView(t, []byte(passes+"FAIL cart\n"), last, nil, 1, 1); strings.Contains(view, "same as before") || !strings.Contains(view, "1 failure lines of the last run are gone") {
		t.Errorf("a fixed failure went unmentioned:\n%s", view)
	}
}

func TestLinterFindingsKeepTheirFile(t *testing.T) {
	snapshotTestEnv(t)
	file := func(name string, lines ...string) string {
		return "/shop/src/" + name + ".js\n  " + strings.Join(lines, "\n  ") + "\n\n"
	}
	warn := func(n int) string { return fmt.Sprintf("%d:9  warning  'x%d' is never used  no-unused-vars", n, n) }
	rest := ""
	for i := range 20 {
		rest += file(fmt.Sprintf("module%d", i), warn(i+20), warn(i+50))
	}
	green := rest + file("email", warn(1), warn(2), warn(3), warn(4), warn(5)) + file("billing", warn(7))
	check := func(raw string) string {
		var out bytes.Buffer
		s := newRerunStream(&out, []byte(green), []byte(green))
		s.diagnostics = true
		s.Write([]byte(raw))
		s.finish(1, rerunBaseline{recorded: true})
		return out.String()
	}
	if view := check(green + "✖ 47 problems (0 errors, 47 warnings)"); strings.Contains(view, ".js") {
		t.Errorf("a file name without findings:\n%s", view)
	}
	broken := "6:1  error  'gone' is not defined  no-undef"
	view := check(rest + file("email", warn(1), warn(2), warn(3), warn(4), warn(5), broken) + file("billing", warn(7)))
	if a, b := strings.Index(view, "/shop/src/email.js"), strings.Index(view, broken); a < 0 || b < a {
		t.Errorf("an error without its file:\n%s", view)
	}
	view = check(rest + file("email", warn(1), warn(2), warn(3), warn(4)) + file("billing", warn(7), warn(5)))
	if a, b := strings.Index(view, "/shop/src/billing.js"), strings.Index(view, warn(5)); a < 0 || b < a || strings.Contains(view, "same as before") {
		t.Errorf("a warning that moved to another file was taken for an old one:\n%s", view)
	}
}

func TestPassingListsAreFaithful(t *testing.T) {
	for name, step := range map[string]struct {
		in         string
		want, lack []string
	}{
		"heading word in a name": {strings.Repeat("tests/test_FILENAME_a.py::test_x PASSED\n", 1) + "tests/test_FILENAME_a.py::test_y PASSED\ntests/test_FILENAME_a.py::test_z PASSED\ntests/test_FILENAME_a.py::test_w PASSED\n",
			[]string{"tests/test_FILENAME_a.py::test_x PASSED\n"}, []string{"FILEtest_x"}},
		"go test that did not finish": {"=== RUN   TestNew\n--- PASS: TestNew (0.00s)\n=== RUN   TestB\n--- PASS: TestB (0.00s)\n=== RUN   TestC\n--- PASS: TestC (0.00s)\n=== RUN   TestD\n--- PASS: TestD (0.00s)\nPASS\n=== RUN   TestNew\nwaiting\npanic: test timed out\n",
			[]string{"=== RUN   TestNew\nwaiting\npanic"}, nil},
		"tests that did not report": {"=== RUN   TestP\n" + strings.Repeat("=== RUN   TestP/case_with_a_long_name\n", 1) + "=== RUN   TestP/case_b\n=== RUN   TestP/case_c\n=== RUN   TestP/case_d\n--- PASS: TestQ (0.00s)\n--- PASS: TestR (0.00s)\n--- PASS: TestS (0.00s)\n--- PASS: TestT (0.00s)\n--- FAIL: TestP (0.00s)\n",
			[]string{"=== RUN   TestP/case_d\n"}, []string{"RUN TestP", "passing, each as: ==="}},
		"skipped TAP tests": {"ok 1 - a # SKIP\nok 2 - b # SKIP\nok 3 - c # SKIP\nok 4 - d # SKIP\nok 5 - e # SKIP\nok 6 - f # SKIP\nok 7 - g # TODO\n", []string{"ok 7 - g # TODO"}, []string{"passing"}},
		"rows of dots":      {strings.Repeat(strings.Repeat(".", 72)+" [  8%]\n", 1) + strings.Repeat(".", 71) + "s [ 16%]\n" + strings.Repeat(".", 70) + "ss [ 24%]\n" + strings.Repeat(".", 69) + "sss [ 32%]\n", nil, []string{"passing"}},
		"slow ctest": {" 1/5 Test  #1: alpha ....   Passed    0.01 sec\n 2/5 Test  #2: beta .....   Passed   91.73 sec\n 3/5 Test  #3: gamma ....   Passed    0.01 sec\n 4/5 Test  #4: delta ....   Passed    0.01 sec\n 5/5 Test  #5: epsilon ...   Passed    0.01 sec\n",
			[]string{"91.73 sec"}, nil},
		"output after the last verdict": {"✓ a > one\n✓ a > two\n✓ b > one\n✓ b > two\n✓ a > three\n✓ b > three\n✓ a > four\n✓ b > four\n✓ a > five\n✓ a > six and a longer name\nboom\n",
			[]string{"✓ a > six and a longer name\nboom"}, nil},
		"slow TAP test": {"ok 1 - a\n  ---\n  duration_ms: 0.5\n  ...\nok 2 - b\n  ---\n  duration_ms: 34000.5\n  ...\nok 3 - c\n  ---\n  duration_ms: 0.5\n  ...\nok 4 - d\n  ---\n  duration_ms: 0.5\n  ...\n",
			[]string{"ok 2 - b # 34000 ms"}, []string{"duration_ms: 0.5"}},
		"ambiguous reference": {"A\nTraceback:\n  alpha one\n  alpha two two two two\n  end of the trace here\nB\nTraceback:\n  beta one and some more words to make this long\n  beta two and some more words to make this long\n  end of the trace here\nC\nTraceback:\n  beta one and some more words to make this long\n  beta two and some more words to make this long\n  end of the trace here\n",
			[]string{"C\n[same 4 lines as above, with: beta one and some more words to make this long]"}, nil},
	} {
		view := string(foldLog([]byte(step.in)))
		for _, want := range step.want {
			if !strings.Contains(view, want) {
				t.Errorf("%s: missing %q in\n%s", name, want, view)
			}
		}
		for _, lack := range step.lack {
			if strings.Contains(view, lack) {
				t.Errorf("%s: found %q in\n%s", name, lack, view)
			}
		}
	}
	// Groups that cannot be shortened must not be scanned again for every line.
	var many strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&many, "=== RUN   TestCase/%d\n✓ slow %d (1.%d s)\n", i, i, i)
	}
	start := time.Now()
	foldLog([]byte(many.String()))
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("10,000 lines took %v", took)
	}
	if hasFoldMarkers([]byte("[xUnit.net 00:00:00.23]   Shop.CartTest [FAIL]")) || !hasFoldMarkers([]byte("a\n[x12]\n")) {
		t.Error("fold marker recognition")
	}
}

func TestRerunGivesLinesBack(t *testing.T) {
	first := jestRun(3, "")
	for name, tail := range map[string]string{
		"sensitive":      "password: hunter2\n",
		"spoofed marker": "[12 unchanged lines]\nlast\n",
		"binary":         "\x00\n",
		"unwritable":     "",
		"oversize":       strings.Repeat("y", filterLimit) + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			snapshotTestEnv(t)
			if name == "unwritable" {
				path := filepath.Join(t.TempDir(), "file")
				if err := os.WriteFile(path, nil, 0600); err != nil {
					t.Fatal(err)
				}
				t.Setenv("LODECUT_STATE_DIR", path)
			}
			raw := append(jestRun(7, ""), tail...)
			var out bytes.Buffer
			s := newRerunStream(&out, first, first)
			s.Write(raw[:len(raw)-len(tail)])
			io.WriteString(s, tail)
			s.finish(0, rerunBaseline{recorded: true})
			view := out.String()
			for i := range 60 {
				if !strings.Contains(view, fmt.Sprintf("PASS src/module-%02d.test.js", i)) {
					t.Fatalf("module %d was lost:\n%.2000s", i, view)
				}
			}
			if !strings.Contains(view, tail) || strings.Contains(view, "[full output:") {
				t.Fatal("tail missing or an unstored output was advertised")
			}
		})
	}
}

func TestRerunQuietCommandShowsWhereItIs(t *testing.T) {
	snapshotTestEnv(t)
	first := []byte(strings.Repeat("--- PASS: TestEarlier (0.00s)\n", 80) + "=== RUN   TestDeadlock\n--- PASS: TestDeadlock (0.01s)\n")
	var out bytes.Buffer
	s := newRerunStream(&out, first, first)
	s.Write([]byte(strings.Repeat("--- PASS: TestEarlier (0.00s)\n", 80) + "=== RUN   TestDeadlock\nwaiting for lo"))
	if out.Len() != 0 {
		t.Fatalf("unchanged output shown early: %q", out.String())
	}
	s.progress(time.Now().Add(3 * time.Second))
	if want := "[80 unchanged lines]\n=== RUN   TestDeadlock\nwaiting for lo"; out.String() != want {
		t.Fatalf("got %q", out.String())
	}
	s.Write([]byte("ck\nnew line\n"))
	if !strings.HasSuffix(out.String(), "waiting for lock\nnew line\n") {
		t.Fatalf("got %q", out.String())
	}
}

func TestRerunRecords(t *testing.T) {
	snapshotTestEnv(t)
	pass, fail := jestRun(3, ""), jestRun(4, "src/module-20.test.js")
	if rerunLoad("k", "p").found {
		t.Fatal("found a run that never happened")
	}
	rerunRemember("k", "p", false, pass, 0, true)
	rerunRemember("k", "p", true, fail, 1, true)
	base := rerunLoad("k", "p")
	if !base.found || base.exit != 1 || !bytes.Equal(base.last, fail) || !bytes.Equal(base.pass, pass) {
		t.Fatal("last and last passing run were not both kept")
	}
	if rerunLoad("other", "q").found {
		t.Fatal("runs leak between scopes")
	}
	// An evicted entry must not be mistaken for a run without output.
	dir, _ := entriesDir()
	if err := os.Remove(filepath.Join(dir, nativeID(pass)+".gz")); err != nil {
		t.Fatal(err)
	}
	if base = rerunLoad("k", "p"); !base.found || base.pass != nil {
		t.Fatal("evicted passing run still used")
	}
	rerunRemember("k", "p", true, append(pass, "token: abc\n"...), 0, true)
	if base = rerunLoad("k", "p"); base.recorded || base.last != nil {
		t.Fatal("an unstorable run must clear the last run")
	}
}

func TestRerunChild(t *testing.T) {
	if os.Getenv("RTK_RERUN_TEST_CHILD") != "1" {
		return
	}
	failing, code := os.Getenv("RTK_RERUN_TEST_FAILING"), 0
	if failing != "" {
		code = 3
	}
	os.Stdout.WriteString("banner\n")
	if os.Getenv("RTK_RERUN_TEST_ORDER") == "1" {
		for i := range 40 {
			fmt.Fprintf(os.Stdout, "suite %d\n", i)
			fmt.Fprintf(os.Stderr, "suite %d: FAILED\n", i)
		}
		os.Exit(1)
	}
	milliseconds := time.Now().Nanosecond()%900 + 1
	if fixed, err := strconv.Atoi(os.Getenv("RTK_RERUN_TEST_TIMING")); err == nil && fixed > 0 {
		milliseconds = fixed
	}
	os.Stderr.Write(jestRun(milliseconds, failing))
	os.Exit(code)
}

// Jest reports on stderr. Each stream, the exit status and the session scope
// must survive real processes.
func TestRerunProcesses(t *testing.T) {
	snapshotTestEnv(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RTK_RERUN_TEST_CHILD", "1")
	for i, step := range []struct {
		session, failing string
		code             int
		short            bool
	}{
		{"one", "", 0, false},
		{"one", "", 0, true},
		{"two", "", 0, false},
		{"one", "src/module-20.test.js", 3, true},
		{"one", "src/module-20.test.js", 3, true},
		{"one", "", 0, true},
	} {
		t.Setenv("RTK_RERUN_TEST_FAILING", step.failing)
		var stdout, stderr bytes.Buffer
		code := runRerun(step.session, "", []string{exe, "-test.run=^TestRerunChild$"}, nil, &stdout, &stderr)
		view := stdout.String()
		if code != step.code || stderr.Len() != 0 || !strings.HasPrefix(view, "banner\n") && !step.short || !strings.Contains(view, "480 total") {
			t.Fatalf("step %d: exit %d, stderr %q, stdout:\n%s", i, code, stderr.String(), view)
		}
		if !step.short && !strings.Contains(view, "[Lodecut rerun: output kept") && !strings.Contains(view, "[full output: ") {
			t.Fatalf("step %d: kept output without saying so:\n%s", i, view)
		}
		if short := strings.Contains(view, "unchanged lines]") && len(view) < 1200; short != step.short {
			t.Fatalf("step %d: short=%t, %d bytes:\n%s", i, short, len(view), view)
		}
		if step.failing != "" && !strings.Contains(view, "Received: -1") {
			t.Fatalf("step %d: failure hidden:\n%s", i, view)
		}
	}
}

// The review's case: errors must stay below the suite that caused them.
func TestStreamsStayInOrder(t *testing.T) {
	snapshotTestEnv(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RTK_RERUN_TEST_CHILD", "1")
	t.Setenv("RTK_RERUN_TEST_ORDER", "1")
	want := "banner\n"
	for i := range 40 {
		want += fmt.Sprintf("suite %d\nsuite %d: FAILED\n", i, i)
	}
	var stdout, stderr bytes.Buffer
	code := runTerminalStreams("Store", []string{exe, "-test.run=^TestRerunChild$"}, nil, &stdout, &stderr)
	if code != 1 || stdout.String() != want || stderr.Len() != 0 {
		t.Fatalf("exit %d, stderr %q, stdout:\n%s", code, stderr.String(), stdout.String())
	}
}

func TestRerunCommands(t *testing.T) {
	for _, command := range []string{"npm test", "pnpm run test", "npx jest src/a.test.js", "vitest run", "pytest -v", "python -m pytest tests", "python -m unittest -v", "node --test", "go test ./...", "cargo test --release", "dotnet test"} {
		if !testCommand(command) {
			t.Errorf("not recognized as a test command: %s", command)
		}
	}
	for _, command := range []string{"npm run build", "go build ./...", "cargo check", "npx tsc --noEmit", "make build", "git status", "npm run lint"} {
		if testCommand(command) {
			t.Errorf("wrongly recognized as a test command: %s", command)
		}
	}
}

type slowWriter struct{ bytes.Buffer }

func (w *slowWriter) Write(data []byte) (int, error) {
	time.Sleep(20 * time.Millisecond)
	return w.Buffer.Write(data)
}

// A review found that a command's last lines were lost while the filter was
// still busy with a large earlier part. The command must not wait for it.
func TestPumpDoesNotHoldUpTheCommand(t *testing.T) {
	out, want := &slowWriter{}, ""
	p := newPump(out)
	start := time.Now()
	for i := range 40 {
		line := fmt.Sprintf("line %d\n", i)
		want += line
		if _, err := io.WriteString(p, line); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took > 200*time.Millisecond {
		t.Fatalf("writing took %v", took)
	}
	if err := p.Close(); err != nil || out.String() != want {
		t.Fatalf("%v, got %q", err, out.String())
	}
}

func TestTargetedCommands(t *testing.T) {
	for _, command := range []string{
		"npm test -- src/cart.test.ts", "npm test src/cart.test.ts", "npm run test:unit -- src/cart.test.ts", "pnpm test src/a.test.ts", "yarn test src/a.test.ts",
		"npx jest src/cart.test.ts -t 'adds tax (10%)'", "npx vitest run src/a.test.ts -t \"adds tax\"", "node --test --test-name-pattern=total a.test.cjs",
		"pytest tests/test_cart.py::TestCart::test_total", "pytest tests/test_cart.py::test_total[1-2] -x -q", "python -m pytest -k 'cart and not slow' --tb=short",
		"python -m unittest tests.test_cart.CartTest.test_total", "go test ./src -run TestLogin -count=1 -v", "go test ./src -run '^TestLogin$/^expired$'",
		"cargo test cart::tests::adds_tax", "cargo test -p shop adds_tax", "dotnet test --filter 'FullyQualifiedName~Cart&Category!=Slow'", "gradle test --tests 'shop.CartTest.adds*'",
	} {
		if !targetedTest(command) || !testCommand(command) {
			t.Errorf("not covered: %s", command)
		}
	}
	for _, command := range []string{
		"npm test; whoami", "npm test -- a.ts; whoami", "npm test -- $env:X", "npm test -- \"$env:X\"", "npm test -- \"$(whoami)\"", "npm test -- `whoami`", "npm test -- a.ts | iex",
		"npm test -- 'a' + 'b'", "npm test -- 'a''b'", "npm test -- 'a’; whoami; ‘b'", "npm test -- \"a”; whoami; “b\"", "npm test -- @args", "npm test -- a,b", "npm test -- (whoami)",
		"npm test -- {a}", "npm test -- a > b", "npm test -- a\nwhoami", "npm test --  a", "npm test -- --token abc", "npm test --prefix ..", "npm run deploy", "npm run test:unit; ls",
		"pytest 'a' whoami;", "pytest --collect-only", "pytest -p plugin", "pytest a.py&whoami", "go test ./src -exec evil", "go test -json ./...", "go test -run=a.b", "go test ./src -run",
		"node --test --test-reporter=tap", "npx jest --json", "npx vitest", "vitest --watch", "pytest 'unterminated", "pytest \"--%\" -k \"a b\"", "pytest '--%'", "node --test \"a; b\"", "pytest ''x", "go test \"a\"\"b\"", "cargo run", "go testing",
	} {
		if targetedTest(command) {
			t.Errorf("wrongly covered: %s", command)
		}
	}
}

func TestSentencesAreNotCSV(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	for _, tail := range []string{
		"Test Suites: 1 failed, 40 passed, 41 total\nTests:       3 failed, 317 passed, 320 total\n",
		"?   \texample.com/a\t[no test files]\n?   \texample.com/b\t[no test files]\n",
	} {
		raw := []byte(strings.Repeat("waiting for the test database\n", 400) + tail)
		if view := compactLive(raw, 0); len(view) > 600 || !bytes.Contains(view, []byte(tail)) {
			t.Fatalf("not folded: %d of %d bytes", len(view), len(raw))
		}
	}
	var csv strings.Builder
	csv.WriteString("id, name, count\n")
	for i := range 200 {
		fmt.Fprintf(&csv, "%d, item, %d\n", i, i*3)
	}
	for _, rows := range []string{
		csv.String(),
		strings.Repeat("0, 0, 0\n", 60) + strings.Repeat("1, 0, 0\n", 60),
		strings.Repeat("0, Smith, \"a, b\"\n1, Jones, \"c\"\n", 30),
	} {
		if !structuredOutput([]byte(rows)) {
			t.Fatalf("space-separated CSV must stay structured: %.60q", rows)
		}
	}
}

func TestNumbered(t *testing.T) {
	expand := func(names []string) (out []string) {
		for _, name := range names {
			at := hasRange.FindStringIndex(name)
			if at == nil {
				out = append(out, name)
				continue
			}
			var from, to int
			fmt.Sscanf(name[at[0]:at[1]], "{%d..%d}", &from, &to)
			for ; from <= to; from++ {
				out = append(out, fmt.Sprint(name[:at[0]], from, name[at[1]:]))
			}
		}
		return
	}
	if got := strings.Join(numbered([]string{"a 1 of 9", "a 2 of 9", "a 3 of 9", "007", "008", "009", "b9", "b10", "b11", "last"}), "|"); got != "a {1..3} of 9|007|008|009|b{9..11}|last" {
		t.Fatal(got)
	}
	random := rand.New(rand.NewSource(7))
	pieces := []string{"0", "1", "2", "3", "9", "10", "11", "01", " of ", "x", ".", "-", "é"}
	for i := 0; i < 20000; i++ {
		var names []string
		for len(names) < 12 {
			base := pieces[random.Intn(len(pieces))] + pieces[random.Intn(len(pieces))]
			for n, from := random.Intn(5), random.Intn(12); n >= 0; n-- {
				names = append(names, fmt.Sprint(base, from, pieces[random.Intn(3)*4]))
				from++
			}
		}
		if got := expand(numbered(names)); strings.Join(got, "\n") != strings.Join(names, "\n") {
			t.Fatalf("%q\n%q", names, got)
		}
	}
}

func TestNodeTotals(t *testing.T) {
	totals := "ℹ tests 3\nℹ suites 0\nℹ pass 2\nℹ fail 1\nℹ cancelled 0\nℹ skipped 0\nℹ todo 0\nℹ duration_ms 72.77\n"
	if got := string(foldLog([]byte("one\n" + totals + "two\n"))); got != "one\nℹ tests 3, suites 0, pass 2, fail 1, cancelled 0, skipped 0, todo 0, duration_ms 72.77\ntwo\n" {
		t.Fatal(got)
	}
	for _, same := range []string{"# tests 3\n# pass 3\n", "# tests 3\nℹ suites 0\n# pass 2\nℹ fail 1\n", "# tests of the shop\n# suites\n# pass\n# fail\n"} {
		if got := string(foldLog([]byte(same))); got != same {
			t.Fatal(got)
		}
	}
}

// What the shorter form of passing suites says must be what node --test said.
func TestPassingSuites(t *testing.T) {
	random := rand.New(rand.NewSource(3))
	times := regexp.MustCompile(` \((?:\d{1,3}\.\d+|\d)ms\)$`)
	made := 0
	for range 3000 {
		var raw []string
		serial := 0
		took := func() string {
			if random.Intn(12) == 0 {
				return " (1500.25ms)"
			}
			return fmt.Sprintf(" (%d.%dms)", random.Intn(900), random.Intn(99))
		}
		var suite func(depth int)
		suite = func(depth int) {
			indent := strings.Repeat("  ", depth)
			serial++
			name := fmt.Sprintf("part %d", serial)
			raw = append(raw, indent+"▶ "+name)
			for range 1 + random.Intn(6) {
				if depth < 3 && random.Intn(5) == 0 {
					suite(depth + 1)
				} else {
					serial += random.Intn(2) + 1
					raw = append(raw, fmt.Sprintf("%s  ✔ adds %d items%s", indent, serial, took()))
				}
			}
			raw = append(raw, indent+"✔ "+name+took())
		}
		for range 1 + random.Intn(5) {
			suite(0)
			if random.Intn(3) == 0 {
				raw = append(raw, []string{"a log line", "    at indented.js", ""}[random.Intn(3)])
			}
		}
		view := string(foldLog([]byte(strings.Join(raw, "\n") + "\n")))
		if !strings.Contains(view, suiteNote) || strings.Contains(view, "each as") || strings.Contains(view, "[same") || strings.Contains(view, "▶") {
			continue // some part too small to gain
		}
		made++
		var back []string
		type open struct {
			indent int
			line   string
		}
		var suites []open
		closed := func(indent int) {
			for len(suites) > 0 && suites[len(suites)-1].indent >= indent {
				back = append(back, suites[len(suites)-1].line)
				suites = suites[:len(suites)-1]
			}
		}
		lines := strings.Split(strings.TrimSuffix(view, "\n"), "\n")
		for i, line := range lines {
			body := strings.TrimLeft(line, " ")
			indent := len(line) - len(body)
			next := ""
			if i+1 < len(lines) {
				next = lines[i+1]
			}
			parent := len(next)-len(strings.TrimLeft(next, " ")) > indent
			switch {
			case line+"\n" == suiteNote:
			case line == "[end of the passing suite]":
				closed(0)
			case strings.HasPrefix(body, "✔ ") && parent:
				closed(indent)
				back = append(back, line[:indent]+"▶ "+strings.TrimSuffix(strings.TrimPrefix(body, "✔ "), " (1500.25ms)"))
				suites = append(suites, open{indent, line})
			case len(suites) > 0 && indent > suites[0].indent:
				closed(indent)
				if !strings.HasPrefix(body, "✔ ") {
					line = line[:indent] + "✔ " + body
				}
				at := hasRange.FindStringIndex(line)
				if at == nil {
					back = append(back, line)
					break
				}
				var from, to int
				fmt.Sscanf(line[at[0]:at[1]], "{%d..%d}", &from, &to)
				for ; from <= to; from++ {
					back = append(back, fmt.Sprint(line[:at[0]], from, line[at[1]:]))
				}
			default:
				closed(0)
				back = append(back, line)
			}
		}
		closed(0)
		var want []string
		for _, line := range raw {
			want = append(want, times.ReplaceAllString(line, ""))
		}
		if strings.Join(back, "\n") != strings.Join(want, "\n") {
			t.Fatalf("raw\n%s\nview\n%s\nback\n%s", strings.Join(raw, "\n"), view, strings.Join(back, "\n"))
		}
	}
	if made < 500 {
		t.Fatal(made)
	}
	// A suite with a failing test keeps its lines.
	failing := "▶ cart\n  ✔ adds (0.1ms)\n  ✖ total (0.2ms)\n✖ cart (1.2ms)\n"
	if got := string(foldLog([]byte(failing))); got != failing {
		t.Fatal(got)
	}
	start := time.Now()
	foldLog([]byte(strings.Repeat("▶ a\n▶ b\n  ✔ c (1ms)\n", 20000)))
	if time.Since(start) > 3*time.Second {
		t.Fatal(time.Since(start))
	}
}

// What an adversarial review found: the view must say where a line stands and
// must not call a run the same when a value moved, came back or was swapped.
func TestRerunPlaces(t *testing.T) {
	snapshotTestEnv(t)
	goRun := func(values map[int]int) []byte {
		var b strings.Builder
		for i := range 14 {
			v := 100 + i
			if new, ok := values[i]; ok {
				v = new
			}
			fmt.Fprintf(&b, "=== RUN   TestCase%d\n    case_test.go:9: computed total = %d\n--- PASS: TestCase%d (0.00s)\n", i, v, i)
		}
		return []byte(b.String() + "PASS\nok  \texample.com/shop\t0.01s\n")
	}
	green := goRun(nil)
	_, view := rerunView(t, goRun(map[int]int{3: 107}), green, green, 0, 0)
	if !strings.Contains(view, "TestCase3\n    case_test.go:9: computed total = 107\n") || strings.Contains(view, "TestCase7\n") {
		t.Fatalf("the changed value is not under its test:\n%s", view)
	}
	_, view = rerunView(t, goRun(map[int]int{3: 107, 7: 103}), green, green, 0, 0)
	if strings.Contains(view, "same as before") || strings.Count(view, "computed total") != 2 {
		t.Fatalf("swapped values:\n%s", view)
	}
	// The same without tests.
	plain := func(a, b int) []byte {
		return []byte(strings.Repeat("reading a file with a rather long name\n", 1) + passes(40) + fmt.Sprintf("stock A\n%d\nstock B\n%d\n", a, b))
	}
	_, view = rerunView(t, plain(107, 103), plain(103, 107), plain(103, 107), 0, 0)
	if strings.Contains(view, "same as before") || !strings.Contains(view, "stock A\n107\n") {
		t.Fatalf("swapped lines:\n%s", view)
	}

	// A value that is back is not unchanged.
	shop := func(total, extra, tail string) []byte {
		return []byte("PASS src/cart.test.js\ncart total after discount = " + total + "\n" + extra + passes(40) + tail)
	}
	warning := "(node) DeprecationWarning: old call\n"
	first, second := shop("100", warning, ""), shop("0", "", "FAIL src/a.test.js\n")
	_, view = rerunView(t, shop("100", warning, "FAIL src/b.test.js\n"), second, first, 1, 1)
	if !strings.Contains(view, "discount = 100") || !strings.Contains(view, "DeprecationWarning") {
		t.Fatalf("hid what the last run did not print:\n%s", view)
	}

	// Only TAP and Playwright number their tests.
	_, view = rerunView(t, []byte("ok 500 responses checked\n"+passes(40)), []byte("ok 200 responses checked\n"+passes(40)), nil, 0, 0)
	if !strings.Contains(view, "ok 500 responses checked") {
		t.Fatal(view)
	}
	_, view = rerunView(t, []byte("✓ ok\n"+passes(40)), []byte("✓ ok\n✓ 200 ok\n"+passes(40)), nil, 0, 0)
	if !strings.Contains(view, "(1): ✓ 200 ok]") {
		t.Fatal(view)
	}

	// A test that stopped running is named, also when it failed before.
	cargo := func(names string) string {
		var b strings.Builder
		for _, name := range strings.Fields(names) {
			b.WriteString("test cart::" + name + " ... ok\n")
		}
		for i := range 30 {
			fmt.Fprintf(&b, "test cart::case_number_%d ... ok\n", i)
		}
		return b.String()
	}
	_, view = rerunView(t, []byte("warning: unused variable: `total`\n"+strings.ReplaceAll(cargo("adds"), "cart::", "")),
		[]byte(strings.ReplaceAll(cargo("adds total"), "cart::", "")), nil, 0, 0)
	if !strings.Contains(view, "no pass line this time (1): test total ... ok") {
		t.Fatal(view)
	}
	for _, runner := range []struct{ fail, pass, other string }{
		{"tests/test_a.py::test_seven FAILED [ 50%]", "tests/test_a.py::test_seven PASSED [ 50%]", "tests/test_a.py::test_%d PASSED [ 50%%]"},
		{"--- FAIL: TestSeven (0.00s)", "--- PASS: TestSeven (0.00s)", "--- PASS: TestNumber%d (0.00s)"},
		{"test cart::seven ... FAILED", "test cart::seven ... ok", "test cart::number_%d ... ok"},
	} {
		var others strings.Builder
		for i := range 40 {
			fmt.Fprintf(&others, runner.other+"\n", i)
		}
		last := []byte(others.String() + runner.fail + "\n")
		_, view = rerunView(t, []byte(others.String()), last, nil, 0, 1)
		if !strings.Contains(view, "failed last time and did not report now (1): ") {
			t.Fatalf("%s:\n%s", runner.fail, view)
		}
		_, view = rerunView(t, []byte(others.String()+runner.pass+"\n"), last, nil, 0, 1)
		if strings.Contains(view, "did not report") {
			t.Fatal(view)
		}
	}
}

func passes(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "PASS src/feature-%d.test.js\n", i)
	}
	return b.String()
}

func TestSlowTapTestKeepsItsOwnTime(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "ok %d - quick test number %d of the cart\n", i, i)
	}
	b.WriteString("  ---\n  duration_ms: 5321.5\n  ...\n")
	view := string(foldLog([]byte(b.String())))
	if strings.Count(view, "5321 ms") != 1 || !strings.Contains(view, "ok 30 - quick test number 30 of the cart # 5321 ms") {
		t.Fatal(view)
	}
}

// The comparison must not make a long run wait: it once took a second for
// every 6,000 lines.
func TestLongRerunIsQuick(t *testing.T) {
	snapshotTestEnv(t) // keep retention on a native, isolated state directory
	var raw bytes.Buffer
	for i := 0; i < 60_000; i++ {
		fmt.Fprintf(&raw, "ok %d - test number %d does thing %d\n", i+1, i, i*7919%1000)
	}
	start := time.Now()
	s := newRerunStream(io.Discard, raw.Bytes(), raw.Bytes())
	_, _ = s.Write(raw.Bytes())
	s.finish(0, rerunBaseline{found: true, recorded: true})
	if took := time.Since(start); took > 5*time.Second || len(s.hidden) != 60_000 {
		t.Fatal(took, len(s.hidden))
	}
}

// A loop of fixing one test in a small file must not cost more than without.
func TestSmallRerunCostsNothing(t *testing.T) {
	snapshotTestEnv(t)
	run := func(failing bool) []byte {
		out := "PASS cart.test.js\n"
		for i := 0; i < 8; i++ {
			mark := "\u2713"
			if failing && i == 4 {
				mark = "\u2715"
			}
			out += fmt.Sprintf("  %s keeps the order of item %d (%d ms)\n", mark, i, i)
		}
		return []byte(out + fmt.Sprintf("\nTests: %d failed, %d passed, 8 total\n", map[bool]int{true: 1}[failing], map[bool]int{true: 7, false: 8}[failing]))
	}
	for _, now := range []bool{true, false} {
		var out bytes.Buffer
		s := newRerunStream(&out, run(!now), run(false))
		_, _ = s.Write(run(now))
		s.finish(map[bool]int{true: 1}[now], rerunBaseline{found: true, recorded: true})
		if out.Len() > len(run(now)) {
			t.Fatal(out.String())
		}
	}
}
