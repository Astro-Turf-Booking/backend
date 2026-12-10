package mailer

import (
	"errors"
	"os"

	"github.com/wneessen/go-mail"
)

// Mailer creates a go-mail client connected to Resend's SMTP server.
func Mailer() (*mail.Client, error) {
	apiKey := os.Getenv("RESEND_API_KEY")
	if apiKey == "" {
		return nil, errors.New("RESEND_API_KEY environment variable is missing or empty")
	}

	return mail.NewClient("smtp.resend.com",
		mail.WithPort(587),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithUsername("resend"),
		mail.WithPassword(apiKey),
		mail.WithTLSPolicy(mail.TLSMandatory),
	)
}

// NewMsg creates a new message with the sender already set.
// The sender is read from the RESEND_FROM_EMAIL environment variable.
//func NewMsg() (*mail.Msg, error) {
//	from := os.Getenv("RESEND_FROM_EMAIL")
//	if from == "" {
//		from = defaultFromEmail
//	}
//
//	msg := mail.NewMsg()
//	if err := msg.From(from); err != nil {
//		return nil, fmt.Errorf("invalid sender address %q: %w", from, err)
//	}
//	return msg, nil
//}
