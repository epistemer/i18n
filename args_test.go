package i18n

import (
	"context"
	"fmt"
	"github.com/epistemer/i18n/internal/testtext"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// labelSetup loads a greeting that takes a label, a few labels, and ar next
// to en, with every key translated into Arabic.
func labelSetup(t testing.TB) (*Translator, func(name string) *Translatable) {
	r := release(
		"hello", "Hello %s",
		"server", "Server",
		"failed", "Failed: %s",
		"unreachable", "Cannot reach %s",
		"count", "%s: %d",
	)
	tr := newT(t, testDB(t), r)
	mustLoad(t, tr)
	addLocale(t, tr, "ar")
	putOverride(t, tr, "ar", "hello", testtext.Arabic("hello")+" %s")
	putOverride(t, tr, "ar", "server", testtext.Arabic("server"))
	putOverride(t, tr, "ar", "failed", testtext.Arabic("failed")+": %s")
	putOverride(t, tr, "ar", "unreachable", testtext.Arabic("cannot reach")+" %s")
	putOverride(t, tr, "ar", "count", "%s: %d")
	return tr, func(name string) *Translatable { return &Translatable{name: name, e: r.m[name]} }
}

func TestArgs_LabelInLocale(t *testing.T) {
	tr, k := labelSetup(t)
	hello, server := k("hello"), k("server")

	if got := hello.T(in(tr, "ar"), server); got != testtext.Arabic("hello server") {
		t.Errorf("a label argument renders in the request's locale: %q", got)
	}
	if got := hello.T(in(tr, "en"), server); got != "Hello Server" {
		t.Errorf("source locale: %q", got)
	}
	if got := T(in(tr, "ar"), "hello", DynamicWrap("server")); got != testtext.Arabic("hello server") {
		t.Errorf("T by name with a DynamicWrap argument: %q", got)
	}
}

func TestArgs_WithoutTranslator(t *testing.T) {
	_, k := labelSetup(t)
	if got := k("hello").T(context.Background(), k("server")); got != "Hello Server" {
		t.Errorf("without a translator, the label's code text: %q", got)
	}
}

// A label whose own text takes a label: both levels render in the locale.
func TestArgs_Nested(t *testing.T) {
	tr, k := labelSetup(t)
	failed, unreachable, server := k("failed"), k("unreachable"), k("server")
	reason := Tfunc(func(ctx context.Context, _ ...any) string {
		return unreachable.T(ctx, server)
	})

	if got := failed.T(in(tr, "ar"), reason); got != testtext.Arabic("failed: cannot reach server") {
		t.Errorf("nested labels in the locale: %q", got)
	}
	if got := failed.T(context.Background(), reason); got != "Failed: Cannot reach Server" {
		t.Errorf("nested labels without a translator: %q", got)
	}
}

func TestArgs_Mixed(t *testing.T) {
	tr, k := labelSetup(t)
	args := []any{k("server"), 3}
	if got := k("count").T(in(tr, "ar"), args...); got != testtext.Arabic("server")+": 3" {
		t.Errorf("mixed arguments: %q", got)
	}
	if _, ok := args[0].(*Translatable); !ok {
		t.Errorf("the caller's slice was modified: %#v", args[0])
	}
	if got := k("hello").T(in(tr, "ar"), StaticInt(7)); got != testtext.Arabic("hello")+" 7" {
		t.Errorf("a Static adapter: %q", got)
	}
}

// labelError is both a label and an error, as an errors package value is:
// the label wins.
type labelError struct{}

func (labelError) Error() string                    { return "log text" }
func (labelError) T(context.Context, ...any) string { return "person text" }

type nilLabel struct{ s string }

func (n *nilLabel) T(context.Context, ...any) string { return n.s }

func TestArgs_TerBeatsErrorAndNil(t *testing.T) {
	tr, k := labelSetup(t)
	ctx := in(tr, "en")
	if got := k("failed").T(ctx, labelError{}); got != "Failed: person text" {
		t.Errorf("a Ter that is also an error: %q", got)
	}
	if got := k("failed").T(ctx, (*nilLabel)(nil)); got != "Failed: <nil>" {
		t.Errorf("a nil label pointer: %q", got)
	}
	if got := k("failed").T(ctx, Tfunc(nil)); got != "Failed: <nil>" {
		t.Errorf("a nil Tfunc: %q", got)
	}
	boom := Tfunc(func(context.Context, ...any) string { panic("boom") })
	func() {
		defer func() {
			if p := recover(); p != "boom" {
				t.Errorf("a label's own panic propagates, got %v", p)
			}
		}()
		k("failed").T(ctx, boom)
	}()
}

// stringerFunc is an argument that isn't a label, whose String runs code.
type stringerFunc func() string

func (f stringerFunc) String() string { return f() }

// No code from an argument runs inside T's read transaction: a label's T
// renders before it, and fmt calls String after it. Here the argument writes
// enough to make bbolt grow its file, which takes the mmap lock that every
// open read transaction holds: if the argument ran inside T's View, T would
// never return.
func TestArgs_OutsideTransaction(t *testing.T) {
	for name, arg := range map[string]func(write func() string) any{
		"Ter":      func(w func() string) any { return Tfunc(func(context.Context, ...any) string { return w() }) },
		"Stringer": func(w func() string) any { return stringerFunc(w) },
	} {
		t.Run(name, func(t *testing.T) {
			tr, k := labelSetup(t)
			big := strings.Repeat("x", 16<<20)
			errc := make(chan error, 1)
			write := func() string {
				errc <- tr.Set("ar", "server", big)
				return "written"
			}
			done := make(chan string, 1)
			go func() { done <- k("hello").T(in(tr, "ar"), arg(write)) }()
			select {
			case got := <-done:
				if err := <-errc; err != nil {
					t.Fatal(err)
				}
				if got != testtext.Arabic("hello")+" written" {
					t.Errorf("got %q", got)
				}
			case <-time.After(30 * time.Second):
				// Not t.Fatal or panic: testing runs the store's cleanup
				// either way, and closing the store waits for the stuck
				// reader.
				fmt.Fprintf(os.Stderr, "FAIL: TestArgs_OutsideTransaction/%s: T deadlocked: the argument ran inside T's transaction\n", name)
				os.Exit(1)
			}
		})
	}
}

// TestArgs_Stress renders nested label arguments while other goroutines Set
// and Reset the same keys. It runs for I18N_STRESS (a Go duration), or for a
// moment by default. Run it under -race: I18N_STRESS=10m go test -race -run
// TestArgs_Stress -timeout 15m.
func TestArgs_Stress(t *testing.T) {
	d := 500 * time.Millisecond
	if s := os.Getenv("I18N_STRESS"); s != "" {
		var err error
		if d, err = time.ParseDuration(s); err != nil {
			t.Fatal(err)
		}
	}
	tr, k := labelSetup(t)
	failed, unreachable, server := k("failed"), k("unreachable"), k("server")
	reason := Tfunc(func(ctx context.Context, _ ...any) string {
		return unreachable.T(ctx, server)
	})

	// Every text a writer can leave, per key: the reader accepts any
	// combination, and nothing else.
	servers := []string{testtext.Arabic("server"), testtext.Arabic("server two"), "Server"}
	reasons := []string{testtext.Arabic("cannot reach") + " %s", testtext.Arabic("unable to reach") + " %s"}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	var writes, reads atomic.Int64
	var failure atomic.Value

	for w := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				var err error
				switch (i + w) % 5 {
				case 0:
					err = tr.Set("ar", "server", testtext.Arabic("server two"))
				case 1:
					_, err = tr.Reset("ar", "server")
				case 2:
					err = tr.Set("ar", "server", testtext.Arabic("server"))
				case 3:
					err = tr.Set("ar", "unreachable", reasons[i/5%2])
				case 4:
					// A text of up to 4 MB on a key the readers don't use,
					// so the file grows under the readers. bbolt remaps
					// only when its mapping doubles, so this happens early in
					// a run; TestArgs_OutsideTransaction covers the remap
					// itself.
					pad := strings.Repeat("x", (i%64+1)<<16)
					err = tr.Set("ar", "count", "%s: %d"+pad)
				}
				if err != nil {
					failure.CompareAndSwap(nil, err)
					return
				}
				writes.Add(1)
			}
		}()
	}
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := in(tr, "ar")
			for {
				select {
				case <-stop:
					return
				default:
				}
				got := failed.T(ctx, reason)
				ok := false
				for _, r := range reasons {
					for _, s := range servers {
						if got == testtext.Arabic("failed")+": "+fmt.Sprintf(r, s) {
							ok = true
						}
					}
				}
				if !ok {
					failure.CompareAndSwap(nil, fmt.Errorf("unexpected text %q", got))
					return
				}
				reads.Add(1)
			}
		}()
	}

	deadline := time.After(d)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	start := time.Now()
wait:
	for {
		select {
		case <-deadline:
			break wait
		case now := <-tick.C:
			if failure.Load() != nil {
				break wait
			}
			if s := int(now.Sub(start).Seconds()); s%60 == 0 {
				t.Logf("%ds: %d reads, %d writes", s, reads.Load(), writes.Load())
			}
		}
	}
	close(stop)
	wg.Wait()
	if err, _ := failure.Load().(error); err != nil {
		t.Fatal(err)
	}
	if reads.Load() == 0 || writes.Load() == 0 {
		t.Fatalf("nothing ran: %d reads, %d writes", reads.Load(), writes.Load())
	}
	t.Logf("%v: %d reads, %d writes", d, reads.Load(), writes.Load())
}

func TestWith(t *testing.T) {
	tr, k := labelSetup(t)
	count, server, hello := k("count"), k("server"), k("hello")
	putOverride(t, tr, "ar", "server", "SERVER") // a translation, in any script

	b := count.With(server, 3)
	if got := b.T(in(tr, "ar")); got != "SERVER: 3" {
		t.Errorf("ar: %q", got)
	}
	if got := b.T(in(tr, "en")); got != "Server: 3" {
		t.Errorf("en: the label argument renders in the locale it renders in: %q", got)
	}
	if got := b.T(context.Background()); got != "Server: 3" {
		t.Errorf("without a translator: %q", got)
	}
	if got := b.T(in(tr, "ar"), "ignored", 9); got != "SERVER: 3" {
		t.Errorf("arguments given at render time are ignored: %q", got)
	}
	if _, ok := b.(Ker); ok {
		t.Error("a bound label must not be a Ker: a flash would keep its key and drop its arguments")
	}

	args := []any{server, 3}
	copied := count.With(args...)
	args[1] = 99
	if got := copied.T(in(tr, "en")); got != "Server: 3" {
		t.Errorf("With copies its arguments: %q", got)
	}

	putOverride(t, tr, "ar", "hello", "HELLO %d") // no longer fits "Hello %s"
	if got := hello.With(server).T(in(tr, "ar")); got != "Hello SERVER" {
		t.Errorf("a misfit override falls back to the code's text: %q", got)
	}
}

func TestWith_AnyTer(t *testing.T) {
	if With(nil, 1) != nil {
		t.Error("With(nil) should be nil")
	}
	var missing *Translatable // a miss in a map[X]*Translatable
	if missing.With(1) != nil || With(missing, 1) != nil {
		t.Error("With of a nil *Translatable should be nil")
	}
	var nilFunc Tfunc
	if With(nilFunc, 1) != nil {
		t.Error("With of a nil Tfunc should be nil")
	}
	a, b := DynamicWrap("x").With(1), DynamicWrap("x").With(1)
	if a == b {
		t.Error("two bound values are distinct")
	}
	sum := Tfunc(func(_ context.Context, args ...any) string { return fmt.Sprint(args...) })
	if got := With(sum, "a", 1).T(context.Background(), "ignored"); got != "a1" {
		t.Errorf("With over a Tfunc: %q", got)
	}
	if got := DynamicWrap("never.seen").With(1).T(context.Background()); got != "never.seen" {
		t.Errorf("an unknown key renders as itself: %q", got)
	}
}
