package gateway

// The request archive: with it on (settings' RequestArchive), each call the
// gateway serves is kept — the headers and bodies both ways, every secret
// taken out first — in the user's own S3 bucket, the one sync keeps its
// backup in, at <prefix>/magpie/archive/<date>/<id>.json, or, while sync
// has no bucket and RequestArchiveLocal is on, in the same file on this
// computer (archive/local.go): the call's date, in UTC, and an id of its own,
// sent back on the response as X-Magpie-Archive-Id. The call, and its rows
// in the usage log, carry "<date>/<id>", for the Gateway and Usage pages to
// read it back by.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"

	gwarchive "github.com/lovephilo/mini-magpie/internal/gateway/archive"
	"github.com/lovephilo/mini-magpie/internal/provider"
	"github.com/lovephilo/mini-magpie/internal/redact"
)

// Exported bridge aliases to internal/gateway/archive preserving the public
// gateway archive and wire-header APIs.
type (
	Putter          = gwarchive.Putter
	ArchivePart     = gwarchive.Part
	DiskArchive     = gwarchive.DiskArchive
	CallHeaders     = gwarchive.CallHeaders
	UpstreamHeaders = gwarchive.UpstreamHeaders
)

type (
	spool     = gwarchive.Spool
	headerLog = gwarchive.HeaderLog
)

const (
	ArchiveHeader   = gwarchive.Header
	headerTriesMost = gwarchive.HeaderTriesMost
)

var ErrNotArchived = gwarchive.ErrNotArchived

func SetArchiveBucket(fn func() (Putter, bool)) (restore func()) { return gwarchive.SetBucket(fn) }
func ArchiveName(date, id string) (string, bool)                 { return gwarchive.Name(date, id) }
func LocalArchiveCap() int64                                     { return gwarchive.LocalCap() }
func LocalArchive() *DiskArchive                                 { return gwarchive.Local() }
func BucketArchiveCap() int64                                    { return gwarchive.BucketCap() }
func KeepBucketArchiveBounded(ctx context.Context)               { gwarchive.KeepBucketBounded(ctx) }

func archiveLimit() int64                            { return gwarchive.Limit() }
func archiveObject(name string) bool                 { return gwarchive.IsObject(name) }
func headerLogged(h http.Handler) http.Handler       { return gwarchive.HeaderLogged(h) }
func headerLogOf(ctx context.Context) *headerLog     { return gwarchive.HeaderLogOf(ctx) }
func scrubHeaders(h http.Header) map[string][]string { return gwarchive.ScrubHeaders(h) }
func scrubQuery(q string) string                     { return gwarchive.ScrubQuery(q) }
func scrubURL(u *url.URL) string                     { return gwarchive.ScrubURL(u) }
func upstreamBegins(req *http.Request, plugin string) func(*http.Response, error) {
	return gwarchive.UpstreamBegins(req, plugin)
}

func init() {
	// a plugin's account sends through the plugin, past the gateway's
	// transport (provider.Provider.Do)
	provider.SetSendsThroughPlugin(func(id string, req *http.Request) func(*http.Response, error) {
		return gwarchive.UpstreamBegins(req, id)
	})
}

// Headers is c's headers both ways, masked, nil when none were kept (a
// call from before this, or one magpie made for itself).
func (c Call) Headers() *CallHeaders {
	return c.headers.Masked()
}

// archiveQueue is how many calls wait for their upload at most: their
// bodies wait in files, so only their headers are held, however fast calls
// come.
const archiveQueue = 16

// wire is what an archived call keeps besides what Call has: the request's
// method, path, headers and whole body, the response's, and where it goes.
type wire struct {
	name         string // <date>/<id>
	method, path string
	query        string // its secrets taken out on the way (a key= Gemini's way)
	req          http.Header
	body         []byte // the request's, until it is written to reqFull
	reqFull      *spool
	res          *captureResponseWriter
	to           Putter
}

// archiving is r's wire when the archive is on, nil otherwise: nothing is
// kept, and nothing sent. body is the request's, as Recent calls has it
// before the first 256 KB is cut from it.
func archiving(r *http.Request, res *captureResponseWriter, start time.Time, body []byte) *wire {
	to, ok := gwarchive.Dest()
	if !ok {
		return nil
	}
	name, id := gwarchive.NewID(start)
	res.Header().Set(ArchiveHeader, id)
	res.full = &spool{Limit: archiveLimit()}
	return &wire{name: name, method: r.Method, path: r.URL.Path,
		query: r.URL.RawQuery, req: r.Header.Clone(), body: body, res: res, to: to}
}

// archiveOwn keeps a call magpie made itself, which no client sent it
// (a Jev classifier's System One question, systemOne), as archive keeps
// one it served: sent is the request as it went, with the headers magpie
// signed it with (their secrets are taken out as a client's are), and
// status, head and answer what came back. It is the name c is kept at,
// "" with the archive off.
func archiveOwn(c Call, sent *http.Request, body []byte, status int, head http.Header, answer []byte) string {
	to, ok := gwarchive.Dest()
	if !ok || sent == nil {
		return ""
	}
	name, _ := gwarchive.NewID(c.Time)
	c.Archive, c.Status, c.wire = name, status, nil
	w := &wire{name: name, method: sent.Method, path: sent.URL.Path, query: sent.URL.RawQuery, req: sent.Header.Clone(), to: to}
	req, res := &spool{Limit: archiveLimit()}, &spool{Limit: archiveLimit()}
	req.Add(body)
	res.Add(answer)
	if head == nil {
		head = http.Header{}
	}
	queueArchive(archiveJob{c: c, w: w, resHead: head.Clone(), req: req, res: res})
	return name
}

// archiveName is where the archive keeps c, "<date>/<id>", or "" when it
// isn't kept: what its usage rows carry.
func (c *Call) archiveName() string {
	if c.wire != nil {
		return c.wire.name
	}
	return c.Archive
}

// discardArchive drops what a call's archive kept that never went to the
// queue — a request that ended without being recorded.
func discardArchive(res *captureResponseWriter) {
	if res.full != nil {
		res.full.Discard()
	}
}

// Archived is a call as the archive keeps it.
type Archived struct {
	ID       string      `json:"id"`   // <date>/<id>
	Call     Call        `json:"call"` // as Recent calls has it, its bodies below
	Request  ArchivePart `json:"request"`
	Response ArchivePart `json:"response"`
	// Upstream: each request magpie sent upstream for it, its headers
	// both ways (archive/headers.go), their secrets taken out; none in an
	// archive from before them
	Upstream []UpstreamHeaders `json:"upstream,omitempty"`
	// UpstreamMore: the upstream requests past those, not kept
	UpstreamMore int `json:"upstreamMore,omitempty"`
}

type archiveJob struct {
	c        Call
	w        *wire
	resHead  http.Header
	req, res *spool
}

var (
	archiveOnce sync.Once
	archiveJobs chan archiveJob
	// archivePending counts the uploads queued and under way, for a test
	// to wait for
	archivePending sync.WaitGroup
	archiveMu      sync.Mutex
	archiveErr     string // the last upload's failure, "" once one succeeds
	archiveErrAt   time.Time
)

// archive queues c's upload; c.wire is set.
func archive(c Call) {
	w := c.wire
	// the response's file is the job's now, and the request's body goes
	// to one, so nothing whole is held while the call waits
	req := &spool{Limit: archiveLimit()}
	req.Add(w.body)
	w.body = nil
	res := w.res.full
	w.res.full = nil
	if res == nil {
		res = &spool{}
	}
	queueArchive(archiveJob{c: c, w: w, resHead: w.res.Header().Clone(), req: req, res: res})
}

// queueArchive puts j in the upload queue, or drops it when the queue is
// full.
func queueArchive(j archiveJob) {
	w := j.w
	archiveOnce.Do(func() {
		archiveJobs = make(chan archiveJob, archiveQueue)
		go func() {
			for j := range archiveJobs {
				upload(j)
				archivePending.Done()
			}
		}()
	})
	req, res := j.req, j.res
	archivePending.Add(1)
	select {
	case archiveJobs <- j:
	default:
		archivePending.Done()
		req.Discard()
		res.Discard()
		log.Printf("request archive: %s dropped: %d uploads already waiting", w.name, archiveQueue)
	}
}

func upload(j archiveJob) {
	defer j.req.Discard()
	defer j.res.Discard()
	c := j.c
	c.wire = nil
	c.RequestBody, c.ResponseBody = "", ""
	reqBody, err1 := j.req.Read()
	resBody, err2 := j.res.Read()
	if err := errors.Join(err1, err2); err != nil {
		archiveFailed(j.w.name, err)
		return
	}
	c.Error, c.Fallback = redact.Scrub(c.Error), redact.Scrub(c.Fallback)
	path := j.w.path
	if j.w.query != "" {
		path += "?" + scrubQuery(j.w.query)
	}
	a := Archived{ID: j.w.name, Call: c,
		Request: ArchivePart{Method: j.w.method, Path: path, Headers: scrubHeaders(j.w.req),
			Body: string(redact.ScrubJSON(reqBody)), Size: j.req.Size(), Truncated: j.req.Cut()},
		Response: ArchivePart{Status: c.Status, Headers: scrubHeaders(j.resHead),
			Body: string(redact.ScrubJSON(resBody)), Size: j.res.Size(), Truncated: j.res.Cut()},
	}
	if h := j.c.headers.Masked(); h != nil {
		a.Upstream, a.UpstreamMore = h.Upstream, h.More
	}
	// as it reads in the bucket: a query's & and a body's <tags> as they are
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(a)
	if err == nil {
		// a minute, and a second more for each 256 KB a slow link takes
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute+time.Duration(buf.Len()>>18)*time.Second)
		err = j.w.to.Put(ctx, "archive/"+j.w.name+".json", buf.Bytes())
		cancel()
	}
	if err != nil {
		archiveFailed(j.w.name, err)
		return
	}
	if k, ok := j.w.to.(gwarchive.Keeper); ok {
		gwarchive.BucketAdded(k, "archive/"+j.w.name+".json", int64(buf.Len()), &archivePending)
	}
	archiveMu.Lock()
	archiveErr = ""
	archiveMu.Unlock()
}

func archiveFailed(name string, err error) {
	archiveMu.Lock()
	defer archiveMu.Unlock()
	archiveErr, archiveErrAt = err.Error(), time.Now()
	log.Printf("request archive: %s not uploaded: %v", name, err)
}

// ArchiveError is the last upload's failure, and when; "" once one after
// it went.
func ArchiveError() (string, time.Time) {
	archiveMu.Lock()
	defer archiveMu.Unlock()
	return archiveErr, archiveErrAt
}
