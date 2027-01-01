// Package logging sets up structured logging without personal email addresses.
package logging

import (
	"io"
	"log/slog"
	"regexp"
)

var emailPattern = regexp.MustCompile(`([\p{L}\p{N}._%+\-])[\p{L}\p{N}._%+\-]*@([\p{L}\p{N}.\-]+\.\p{L}{2,})`)

// New returns a JSON logger that masks email addresses in every message and
// attribute, including inside errors from mail servers. On the shared cluster
// the logs can be read by everyone in Scouterna. The first character and the
// domain are kept for debugging; log a member or team ID to identify someone.
func New(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{ReplaceAttr: maskAttr}))
}

func maskAttr(_ []string, a slog.Attr) slog.Attr {
	switch a.Value.Kind() {
	case slog.KindString:
		a.Value = slog.StringValue(MaskEmails(a.Value.String()))
	case slog.KindAny:
		if err, ok := a.Value.Any().(error); ok && err != nil {
			a.Value = slog.StringValue(MaskEmails(err.Error()))
		}
	}
	return a
}

// MaskEmails turns "anna.berg@example.com" into "a***@example.com".
func MaskEmails(s string) string {
	return emailPattern.ReplaceAllString(s, "$1***@$2")
}
