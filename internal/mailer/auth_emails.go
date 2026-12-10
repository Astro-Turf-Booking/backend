package mailer

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"os"

	"github.com/wneessen/go-mail"
)

// HTML template for the password reset email.
const resetPasswordHTMLTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Reset Your Password</title>
</head>
<body style="font-family: Arial, sans-serif; background-color: #f4f6f8; padding: 20px; color: #333;">
    <div style="max-width: 600px; margin: 30px auto; background-color: #ffffff; padding: 32px; border-radius: 8px;">
        <h2 style="color: #10b981;">Reset Your Password</h2>

        <p>We received a request to reset your password.</p>

        <p>Click the button below to choose a new password:</p>

        <p style="text-align: center; margin: 30px 0;">
            <a href="{{.ResetURL}}"
               style="background-color: #10b981; color: #ffffff; padding: 14px 28px; text-decoration: none; border-radius: 6px; font-weight: bold;">
                Reset Password
            </a>
        </p>
		<p>This link expires in 15 minutes.</p>
        <p>If you did not request a password reset, please ignore this email. Your password will remain unchanged.</p>

        <p style="font-size: 13px; color: #6b7280;">
            If the button doesn't work, copy and paste this link into your browser:
            <br>
            <a href="{{.ResetURL}}">{{.ResetURL}}</a>
        </p>
    </div>
</body>
</html>`

// Data passed into the HTML email template.
type resetPasswordEmailData struct {
	ResetURL string
}

// Parse the HTML template once and reuse it.
var parsedResetPasswordTemplate = template.Must(
	template.New("resetPassword").Parse(resetPasswordHTMLTemplate),
)

// SendResetPasswordEmail sends a password reset email.
func SendResetPasswordEmail(
	ctx context.Context,
	m *mail.Client,
	recipientEmail string,
	resetURL string,
) error {

	// Render the HTML email template.
	var htmlBuf bytes.Buffer

	err := parsedResetPasswordTemplate.Execute(&htmlBuf, resetPasswordEmailData{
		ResetURL: resetURL,
	})
	if err != nil {
		return fmt.Errorf("failed to render reset password email: %w", err)
	}

	// Create a new email message.
	msg := mail.NewMsg()

	// Set the sender.
	if err := msg.From(os.Getenv("RESEND_SENDER_EMAIL")); err != nil {
		return fmt.Errorf("failed to set sender: %w", err)
	}

	// Set the recipient.
	if err := msg.To(recipientEmail); err != nil {
		return fmt.Errorf("failed to set recipient: %w", err)
	}

	// Set the subject.
	msg.Subject("Reset Your Turfzone Password")

	// Set the HTML email body.
	msg.SetBodyString(mail.TypeTextHTML, htmlBuf.String())

	// Send the email.
	return m.DialAndSendWithContext(ctx, msg)
}
