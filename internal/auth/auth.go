// Package auth implements the interactive login flows.
//
// Both flows are run by an operator, once, to create the session file.
// The daemon never logs in on its own: if the session is missing or
// invalid it refuses to start and tells the operator to run
// `gramagent login` first.
//
// Use a dedicated phone number for GramAgent. Never log in with your
// main Telegram account for testing.
package auth

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/skip2/go-qrcode"
	"golang.org/x/term"
)

// describeSentCode renders how Telegram delivered the login code so the
// operator knows where to look for it (in-app, SMS, call, ...).
func describeSentCode(sentCode *tg.AuthSentCode) string {
	if sentCode == nil {
		return "unknown"
	}
	var via string
	switch sentCode.Type.(type) {
	case *tg.AuthSentCodeTypeApp:
		via = "Telegram app"
	case *tg.AuthSentCodeTypeSMS:
		via = "SMS"
	case *tg.AuthSentCodeTypeCall:
		via = "phone call"
	case *tg.AuthSentCodeTypeFlashCall:
		via = "flash call"
	case *tg.AuthSentCodeTypeMissedCall:
		via = "missed call"
	case *tg.AuthSentCodeTypeFragmentSMS:
		via = "Fragment SMS"
	case *tg.AuthSentCodeTypeFirebaseSMS:
		via = "Firebase SMS"
	case *tg.AuthSentCodeTypeEmailCode:
		via = "email"
	default:
		via = fmt.Sprintf("%T", sentCode.Type)
	}
	if sentCode.Timeout > 0 {
		via += fmt.Sprintf(" (resend available after %ds)", sentCode.Timeout)
	}
	return via
}

// describeCodeType renders a resend channel (tg.AuthCodeTypeClass).
func describeCodeType(t tg.AuthCodeTypeClass) string {
	switch t.(type) {
	case *tg.AuthCodeTypeSMS:
		return "SMS"
	case *tg.AuthCodeTypeCall:
		return "phone call"
	case *tg.AuthCodeTypeFlashCall:
		return "flash call"
	case *tg.AuthCodeTypeMissedCall:
		return "missed call"
	case *tg.AuthCodeTypeFragmentSMS:
		return "Fragment SMS"
	default:
		return fmt.Sprintf("%T", t)
	}
}

// PhoneLogin logs in with a phone number and a login code, asking for
// the 2FA password only when the account actually has one. It prints
// how Telegram delivered the code and accepts "resend" at the code
// prompt to re-deliver it through the next channel (usually SMS when
// the first attempt went to another Telegram session). All prompts are
// read from stdin.
func PhoneLogin(ctx context.Context, c *telegram.Client, phone string) error {
	if phone == "" {
		var err error
		phone, err = promptLine("Phone number (international format, e.g. +1234567890): ")
		if err != nil {
			return err
		}
	}
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return fmt.Errorf("phone number is empty")
	}

	s := auth.NewSession(c.Auth(), phone, auth.SessionOptions{})
	st, err := s.Start(ctx)
	for err == nil {
		switch v := st.(type) {
		case auth.Ready:
			return nil
		case auth.WaitCode:
			fmt.Printf("Code sent via: %s\n", describeSentCode(v.SentCode))
			if v.NextType != nil {
				fmt.Printf("Type \"resend\" to resend via %s.\n", describeCodeType(v.NextType))
			} else {
				fmt.Println("Telegram offers no resend channel for this code.")
			}
			if !v.ResendAfter.IsZero() {
				fmt.Printf("Resend available after: %s\n", v.ResendAfter.Format("15:04:05"))
			}
			code, perr := promptLine("Login code: ")
			if perr != nil {
				return perr
			}
			code = strings.TrimSpace(code)
			if strings.EqualFold(code, "resend") {
				st, err = s.Resend(ctx, "")
				if errors.Is(err, auth.ErrCannotResend) {
					fmt.Println("Cannot resend yet, wait for the timeout.")
					err = nil
				}
				continue
			}
			st, err = s.Code(ctx, code)
			switch {
			case tgerr.Is(err, "PHONE_CODE_INVALID"):
				fmt.Println("Wrong code, try again.")
				err = nil
			case tgerr.Is(err, "PHONE_CODE_EXPIRED"):
				fmt.Println("Code expired, type \"resend\" for a new one.")
				err = nil
			}
		case auth.WaitPassword:
			pw, perr := promptPassword("2FA password: ")
			if perr != nil {
				return perr
			}
			st, err = s.Password(ctx, auth.PasswordHashFor([]byte(pw)))
			if tgerr.Is(err, "PASSWORD_HASH_INVALID") {
				fmt.Println("Wrong password, try again.")
				err = nil
			}
		case auth.WaitRegistration:
			fmt.Println("This number is not registered yet; creating a new account.")
			first, perr := promptLine("First name: ")
			if perr != nil {
				return perr
			}
			last, perr := promptLine("Last name (optional): ")
			if perr != nil {
				return perr
			}
			st, err = s.SignUp(ctx, strings.TrimSpace(first), strings.TrimSpace(last))
		case auth.WaitEmailAddress:
			email, perr := promptLine("Email to bind to this account: ")
			if perr != nil {
				return perr
			}
			st, err = s.SetEmail(ctx, strings.TrimSpace(email))
		case auth.WaitEmailCode:
			code, perr := promptLine(fmt.Sprintf("Code sent to %s: ", v.Pattern))
			if perr != nil {
				return perr
			}
			st, err = s.EmailCode(ctx, strings.TrimSpace(code))
		case auth.WaitPayment:
			return fmt.Errorf("server requires a payment before sending the code")
		default:
			return fmt.Errorf("unexpected sign-in state %T", st)
		}
	}
	return fmt.Errorf("login failed: %w", err)
}

// QRLogin logs in with a QR code. It prints a login URL; scan it from a
// Telegram app via Settings → Devices → Link Desktop Device.
// The client must have been created with a tg.UpdateDispatcher as its
// update handler so the login-token update reaches this flow.
func QRLogin(ctx context.Context, api *tg.Client, dispatcher tg.UpdateDispatcher, appID int, appHash string) error {
	loggedIn := qrlogin.OnLoginToken(dispatcher)
	q := qrlogin.NewQR(api, appID, appHash, qrlogin.Options{
		Password: func(ctx context.Context) (string, error) {
			return promptPassword("2FA password (leave empty if none): ")
		},
	})
	_, err := q.Auth(ctx, loggedIn, func(ctx context.Context, token qrlogin.Token) error {
		// Optional: also render the QR as a PNG (refreshed with the
		// token) so an operator can scan it from a chat/image.
		if path := os.Getenv("GRAMAGENT_QR_PNG"); path != "" {
			if err := qrcode.WriteFile(token.URL(), qrcode.Medium, 512, path); err != nil {
				fmt.Println("QR PNG write failed:", err)
			} else {
				fmt.Println("QR PNG updated:", path)
			}
		}
		fmt.Println()
		fmt.Println("Open this link in Telegram, or scan the QR code for it")
		fmt.Println("from Settings → Devices → Link Desktop Device:")
		fmt.Println()
		fmt.Println("  " + token.URL())
		fmt.Println()
		fmt.Println("Waiting for you to accept the login…")
		return nil
	})
	if err != nil {
		return fmt.Errorf("QR login failed: %w", err)
	}
	return nil
}

func promptLine(label string) (string, error) {
	fmt.Print(label)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// promptPassword reads a line without echoing it. An empty answer means
// "no password". On a non-terminal stdin it falls back to a visible read.
func promptPassword(label string) (string, error) {
	fmt.Print(label)
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(line), nil
	}
	b, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}
