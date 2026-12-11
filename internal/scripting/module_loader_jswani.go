//go:build asagao_js

package scripting

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/privnet"
)

// maxModuleBytes caps one fetched module (bundler chunks can be large).
const maxModuleBytes = 8 << 20

// moduleLoader runs ES modules (Issue #440). Entry module scripts and
// dynamic import() go through the same resolver: a specifier becomes an
// absolute URL (relative to the referring module, bare ones through the
// document's import map), the module is fetched with the session's HTTP
// client and parsed with jswani.ParseModule.
//
// Jswani requires the identical ModuleRecord for the same module, or
// evaluation fails with "module must be linked before evaluation", so
// every record is cached by its resolved URL (inline entry modules by
// their synthetic name). Everything here is loop-owned: the resolver
// runs on the session loop during Link / Evaluate and fetches
// synchronously.
type moduleLoader struct {
	s       *jswaniSession
	imap    *importMap
	records map[string]*jswani.SourceTextModuleRecord
	// sources holds the source each record was parsed from, keyed
	// like records. The async generator fallback (Issue #396) needs
	// it to re-parse the graph from rewritten sources after a link
	// failure.
	sources map[string]string
	// entryKey / entryBase identify the last entry module, so a
	// link retry can re-parse it under the same key.
	entryKey  string
	entryBase *url.URL
	// bases holds the URL a record's relative specifiers resolve against;
	// names its module name (import.meta.url).
	bases   map[jswani.ModuleRecord]*url.URL
	names   map[jswani.ModuleRecord]string
	inlineN int
}

// installModules wires the module loader: the import map, import.meta
// and dynamic import().
func (s *jswaniSession) installModules() {
	l := &moduleLoader{
		s:       s,
		imap:    documentImportMap(s.doc, s.resolveBaseURL()),
		records: map[string]*jswani.SourceTextModuleRecord{},
		sources: map[string]string{},
		bases:   map[jswani.ModuleRecord]*url.URL{},
		names:   map[jswani.ModuleRecord]string{},
	}
	s.modules = l
	vm := s.vm
	vm.SetGetImportMetaProperties(func(m jswani.ModuleRecord) []jswani.MetaProperty {
		return []jswani.MetaProperty{{Key: "url", Value: vm.ToValue(l.names[m])}}
	})
	vm.SetImportModuleDynamically(func(referrer interface{}, specifier jswani.Value, payload interface{}) {
		rec, err := l.resolve(referrer, specifier.String())
		if err != nil {
			vm.FinishLoadingImportModule(referrer, specifier, payload, nil, vm.NewGoError(err))
			return
		}
		// Jswani links and evaluates the record itself from here.
		vm.FinishLoadingImportModule(referrer, specifier, payload, rec, nil)
	})
}

// runModuleScript runs an entry module script: parse, link, evaluate.
// A failure is returned (the caller logs it) and affects only this
// module. Top-level await leaves the evaluation promise pending; a later
// rejection is logged from a promise handler.
func (s *jswaniSession) runModuleScript(sc Script) error {
	l := s.modules
	rec, err := l.entry(sc)
	if err != nil {
		return err
	}
	if err := rec.Link(); err != nil {
		if !isAsyncGeneratorError(err) || !l.rewriteStoredSources() {
			return fmt.Errorf("module link: %w", err)
		}
		// Issue #396: a module in the graph uses an async
		// generator, which Jswani rejects at link time. The stored
		// sources have been rewritten (async generators become
		// empty async iterators); re-parse the graph and link
		// once more. If that also fails, the original error
		// stands.
		rec2, rerr := l.reparseEntry()
		if rerr != nil {
			return fmt.Errorf("module link: %w", err)
		}
		if lerr := rec2.Link(); lerr != nil {
			return fmt.Errorf("module link: %w", err)
		}
		rec = rec2
	}
	p := s.vm.CyclicModuleRecordEvaluate(rec, l.resolve)
	switch p.State() {
	case jswani.PromiseStateRejected:
		return reasonError(p.Result())
	case jswani.PromiseStatePending:
		l.watch(sc.Name, p)
	}
	return nil
}

// entry returns the record for an entry module script, parsing sc.Source
// the first time. An external module is keyed by its absolute URL so an
// import of the same URL shares the record; an inline one gets a
// synthetic name and resolves against the document base URL.
func (l *moduleLoader) entry(sc Script) (*jswani.SourceTextModuleRecord, error) {
	s := l.s
	docBase := s.resolveBaseURL()
	name := sc.Name
	if s.doc != nil && sc.ref > 0 && sc.ref <= len(s.doc.Scripts) && s.doc.Scripts[sc.ref-1].OrigSrc != "" {
		name = s.doc.Scripts[sc.ref-1].OrigSrc
	}
	key, base := "", docBase
	if name != "inline" {
		if u, err := resolveXHRURL(docBase, name); err == nil {
			u.Fragment = ""
			key, base = u.String(), u
			if rec, ok := l.records[key]; ok {
				return rec, nil
			}
		}
	}
	if key == "" {
		l.inlineN++
		page := ""
		if docBase != nil {
			d := *docBase
			d.Fragment = ""
			page = d.String()
		}
		key = fmt.Sprintf("%s#inline-module-%d", page, l.inlineN)
	}
	l.entryKey, l.entryBase = key, base
	return l.parse(key, base, sc.Source)
}

// rewriteStoredSources applies the async generator fallback to
// every stored module source. It reports whether at least one
// definition was rewritten.
func (l *moduleLoader) rewriteStoredSources() bool {
	changed := false
	for key, src := range l.sources {
		if rw := rewriteAsyncGenerators(src); rw.Count > 0 {
			l.sources[key] = rw.Source
			changed = true
		}
	}
	return changed
}

// reparseEntry discards all parsed records and re-parses the entry
// module from its (possibly rewritten) stored source, under the
// same key as the first parse. Dependencies are re-resolved from
// the stored sources during the next Link.
func (l *moduleLoader) reparseEntry() (*jswani.SourceTextModuleRecord, error) {
	src, ok := l.sources[l.entryKey]
	if !ok {
		return nil, fmt.Errorf("module %s: no stored source to re-parse", l.entryKey)
	}
	l.records = map[string]*jswani.SourceTextModuleRecord{}
	l.bases = map[jswani.ModuleRecord]*url.URL{}
	l.names = map[jswani.ModuleRecord]string{}
	return l.parse(l.entryKey, l.entryBase, src)
}

// parse builds and registers the record for source under key.
func (l *moduleLoader) parse(key string, base *url.URL, source string) (*jswani.SourceTextModuleRecord, error) {
	rec, err := jswani.ParseModule(key, source, l.resolve)
	if err != nil && isAsyncGeneratorError(err) {
		// Issue #396: retry once with async generators rewritten
		// as empty async iterators. (Jswani currently parses async
		// generators fine and only rejects them at link time —
		// runModuleScript handles that path — but keying the same
		// fallback here keeps parse covered if that changes.)
		if rw := rewriteAsyncGenerators(source); rw.Count > 0 {
			if rec2, err2 := jswani.ParseModule(key, rw.Source, l.resolve); err2 == nil {
				rec, err, source = rec2, nil, rw.Source
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("module %s: %w", key, err)
	}
	l.records[key] = rec
	l.bases[rec] = base
	l.names[rec] = key
	l.sources[key] = source
	return rec, nil
}

// resolve is the jswani.HostResolveImportedModuleFunc: it maps spec,
// relative to the referring module, to a (cached) module record.
func (l *moduleLoader) resolve(referrer interface{}, spec string) (jswani.ModuleRecord, error) {
	base := l.s.resolveBaseURL()
	if r, ok := referrer.(jswani.ModuleRecord); ok {
		if b := l.bases[r]; b != nil {
			base = b
		}
	}
	u, err := l.specifierURL(spec, base)
	if err != nil {
		return nil, err
	}
	u.Fragment = ""
	key := u.String()
	if rec, ok := l.records[key]; ok {
		return rec, nil
	}
	if src, ok := l.sources[key]; ok {
		// Already fetched once (e.g. before an async generator
		// link retry discarded the records): parse the stored
		// source instead of fetching again.
		return l.parse(key, u, src)
	}
	src, err := l.fetch(u)
	if err != nil {
		return nil, err
	}
	rec, err := l.parse(key, u, src)
	if err != nil {
		return nil, err
	}
	return rec, nil
}

// specifierURL turns an import specifier into an absolute URL: paths
// and URLs directly, bare specifiers through the import map.
func (l *moduleLoader) specifierURL(spec string, base *url.URL) (*url.URL, error) {
	if strings.HasPrefix(spec, "/") || strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") {
		rel, err := url.Parse(spec)
		if err != nil {
			return nil, fmt.Errorf("invalid module specifier %q: %v", spec, err)
		}
		if base == nil {
			return nil, fmt.Errorf("cannot resolve module specifier %q: no base URL", spec)
		}
		return base.ResolveReference(rel), nil
	}
	if u, err := url.Parse(spec); err == nil && u.Scheme != "" {
		return u, nil
	}
	return l.imap.resolve(spec)
}

// fetch downloads a module's source with the session's HTTP client,
// under the same Private Network Access guard as a dynamic script.
// The job's watchdog is paused while waiting on the network, like a
// modal dialog (Issue #308): fetching a module graph is not script
// execution time, and the guard's Interrupt cannot stop HTTP anyway,
// so a slow graph would otherwise eat the whole time limit before a
// single module ran (Issue #440 review).
func (l *moduleLoader) fetch(u *url.URL) (string, error) {
	s := l.s
	if sch := strings.ToLower(u.Scheme); sch != "http" && sch != "https" {
		return "", fmt.Errorf("cannot load module %s: unsupported scheme %q (only http and https)", u, u.Scheme)
	}
	if err := privnet.Check(s.pageURL, u); err != nil {
		return "", fmt.Errorf("cannot load module %s: %w", u, err)
	}
	guarded := *s.getHTTPClient()
	prevRedirect := guarded.CheckRedirect
	guarded.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := privnet.Check(s.pageURL, req.URL); err != nil {
			return err
		}
		if prevRedirect != nil {
			return prevRedirect(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	req, err := http.NewRequestWithContext(s.ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", fmt.Errorf("cannot load module %s: %w", u, err)
	}
	req.Header.Set("User-Agent", s.ua())
	s.pauseGuard()
	defer s.resumeGuard()
	resp, err := guarded.Do(req)
	if err != nil {
		return "", fmt.Errorf("cannot load module %s: %w", u, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("cannot load module %s: HTTP status %d", u, resp.StatusCode)
	}
	// Read one byte past the cap so an oversize body is rejected
	// instead of executed truncated.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxModuleBytes+1))
	if err != nil {
		return "", fmt.Errorf("cannot load module %s: %w", u, err)
	}
	if len(body) > maxModuleBytes {
		return "", fmt.Errorf("cannot load module %s: too large", u)
	}
	return strings.TrimPrefix(string(body), "\uFEFF"), nil
}

// watch logs a later rejection of a pending evaluation (top-level await).
func (l *moduleLoader) watch(name string, p *jswani.Promise) {
	vm := l.s.vm
	obj := vm.ToValue(p).ToObject(vm)
	then, ok := jswani.AssertFunction(obj.Get("then"))
	if !ok {
		return
	}
	onRejected := vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		l.s.logScriptError(name, reasonError(call.Argument(0)))
		return jswani.Undefined()
	})
	_, _ = then(obj, jswani.Undefined(), onRejected)
}

// reasonError converts a promise rejection reason to an error.
func reasonError(v jswani.Value) error {
	if v == nil {
		return errors.New("module evaluation failed")
	}
	if err, ok := v.Export().(error); ok {
		return err
	}
	if o, ok := v.(*jswani.Object); ok {
		if stack := o.Get("stack"); stack != nil && !jswani.IsUndefined(stack) {
			return errors.New(stack.String())
		}
	}
	return errors.New(v.String())
}
