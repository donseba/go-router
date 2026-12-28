package middleware

import (
	"context"
	"io"
	"net/http"
)

// BodyLimitOptions configures BodyLimit.
type BodyLimitOptions struct {
	// OnTooLarge, when set, answers requests whose Content-Length is over
	// the limit before the handler runs, for example with a page of the
	// application's own. Without it, such requests reach the handler, whose
	// reads of the body fail, as for bodies without a length.
	//
	// It answers before the middleware of the route runs, so on a router it
	// also answers requests a route with a higher limit would take. Set it
	// on the routes when their limits differ.
	OnTooLarge http.Handler
}

// BodyLimit returns middleware that limits request bodies to n bytes, as
// http.MaxBytesHandler does: reading more fails with an *http.MaxBytesError,
// so form parsing and decoding fail, and the server closes the connection
// after the response.
//
//	r.Use(middleware.BodyLimit(1 << 20)) // 1 MiB
//	r.Post("/upload", upload).Use(middleware.BodyLimit(64<<20, middleware.BodyLimitOptions{
//		OnTooLarge: http.HandlerFunc(tooLarge),
//	}))
//
// The limit nearest the handler counts: a route's own limit replaces the one
// of its router, whether it is higher or lower.
//
// A handler tells a body over the limit by the error:
//
//	var tooLarge *http.MaxBytesError
//	if errors.As(err, &tooLarge) { ... }
func BodyLimit(n int64, options ...BodyLimitOptions) func(http.Handler) http.Handler {
	opts := firstOption(options)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if opts.OnTooLarge != nil && r.ContentLength > n {
				opts.OnTooLarge.ServeHTTP(w, r)

				return
			}

			next.ServeHTTP(w, limitBody(w, r, n))
		})
	}
}

// bodyLimitContextKey is the context key of the limitedBody of a request.
type bodyLimitContextKey struct{}

// limitBody returns r with its body limited to n bytes, in place of the
// limit an earlier BodyLimit gave it.
func limitBody(w http.ResponseWriter, r *http.Request, n int64) *http.Request {
	if r.Body == nil {
		return r
	}

	if outer, ok := r.Context().Value(bodyLimitContextKey{}).(*limitedBody); ok {
		outer.setLimit(n)

		if r.Body == outer {
			return r
		}

		// Middleware in between replaced the body, such as with a
		// decompressed one: what the handler reads is limited too.
	}

	body := &limitedBody{w: w, body: r.Body, limit: n}
	r = r.WithContext(context.WithValue(r.Context(), bodyLimitContextKey{}, body))
	r.Body = body

	return r
}

// limitedBody is a request body that fails with an *http.MaxBytesError after
// limit bytes. The limit can change until the body is over it.
type limitedBody struct {
	w     http.ResponseWriter
	body  io.ReadCloser
	limit int64
	read  int64
	// reader limits body to what is left of limit; nil until the next read.
	reader io.Reader
	// err is the error that ended the body.
	err error
}

// setLimit replaces the limit. What was read already counts.
func (b *limitedBody) setLimit(n int64) {
	b.limit = n
	b.reader = nil
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}

	if b.reader == nil {
		b.reader = http.MaxBytesReader(b.w, b.body, b.limit-b.read)
	}

	n, err := b.reader.Read(p)
	b.read += int64(n)

	//nolint:errorlint // http.MaxBytesReader returns this error itself.
	if tooLarge, ok := err.(*http.MaxBytesError); ok {
		// The whole limit, not what was left of it.
		tooLarge.Limit = b.limit
	}

	b.err = err

	return n, err
}

func (b *limitedBody) Close() error {
	return b.body.Close()
}
