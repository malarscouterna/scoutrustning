package logging_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/malarscouterna/scoutrustning/api/internal/logging"
)

func TestLoggerMasksEmails(t *testing.T) {
	var buf bytes.Buffer
	logging.New(&buf).With("admin", "admin@example.org").Error("could not reach åsa@example.com",
		"to", "Anna <anna.berg+x@mail.example.com>",
		"member_id", "3000924",
		"error", errors.New("550 <anna.berg@example.com>: user unknown"),
	)
	out := buf.String()

	for _, want := range []string{
		"å***@example.com", "a***@mail.example.com", "a***@example.org",
		"a***@example.com", "user unknown", `"member_id":"3000924"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log does not contain %s: %s", want, out)
		}
	}
	for _, leak := range []string{"berg", "åsa", "admin@"} {
		if strings.Contains(out, leak) {
			t.Errorf("log leaks %q: %s", leak, out)
		}
	}
}

func TestMaskEmailsLeavesOtherText(t *testing.T) {
	// Message IDs look like addresses but have no top-level domain.
	for _, s := range []string{"booking-1234@notification", "spaces/AAA", "50% @ noon"} {
		if got := logging.MaskEmails(s); got != s {
			t.Errorf("MaskEmails(%q) = %q", s, got)
		}
	}
}
