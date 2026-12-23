package provider

import (
	"bufio"
	"errors"
	"io"
	"net/textproto"
	"strings"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// maxPlainBytes bounds everything a server may say before TLS begins.
const maxPlainBytes = 16 << 10

// startTLS takes conn through the plain words before the TLS handshake of a STARTTLS form; for any other form
// it does nothing. It sends fixed words only. The caller bounds the time.
func startTLS(conn io.ReadWriter, form config.AddressForm) error {
	buffered := bufio.NewReader(io.LimitReader(conn, maxPlainBytes))
	replies := textproto.NewReader(buffered)
	var err error
	switch form {
	case config.AddressIMAPStartTLS:
		err = startIMAP(conn, replies)
	case config.AddressSMTPStartTLS:
		err = startSMTP(conn, replies)
	default:
		return nil
	}
	if err == nil && buffered.Buffered() > 0 {
		// Whatever follows the answer in the clear was put there by someone in between and must not count as part
		// of the protected session.
		err = errors.New("the server sent more than its answer to STARTTLS")
	}
	return err
}

func startIMAP(w io.Writer, replies *textproto.Reader) error {
	// PREAUTH, a session that is logged in already, never allows STARTTLS.
	if greeting, err := replies.ReadLine(); err != nil || !wordsAre(greeting, "*", "OK") {
		return errors.Join(errors.New("the server gave no IMAP greeting"), err)
	}
	if _, err := io.WriteString(w, "a STARTTLS\r\n"); err != nil {
		return err
	}
	for {
		line, err := replies.ReadLine()
		switch {
		case err != nil:
			return err
		case strings.HasPrefix(line, "* ") && !wordsAre(line, "*", "BYE"):
			continue
		case wordsAre(line, "a", "OK"):
			return nil
		}
		return errors.New("the server refused STARTTLS")
	}
}

func startSMTP(w io.Writer, replies *textproto.Reader) error {
	if _, _, err := replies.ReadResponse(220); err != nil {
		return err
	}
	for _, step := range []struct {
		command string
		want    int
	}{{"EHLO localhost\r\n", 250}, {"STARTTLS\r\n", 220}} {
		if _, err := io.WriteString(w, step.command); err != nil {
			return err
		}
		if _, _, err := replies.ReadResponse(step.want); err != nil {
			return err
		}
	}
	return nil
}

// wordsAre reports whether line starts with tag and, in any case, status.
func wordsAre(line, tag, status string) bool {
	fields := strings.Fields(line)
	return len(fields) >= 2 && fields[0] == tag && strings.EqualFold(fields[1], status)
}
