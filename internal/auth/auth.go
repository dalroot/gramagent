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
	"fmt"
	"os"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/tg"
	"github.com/skip2/go-qrcode"
	"golang.org/x/term"
)

// PhoneLogin logs in with a phone number, SMS/Telegram code and an
// optional 2FA password. All prompts are read from stdin.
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

	password, err := promptPassword("2FA password (leave empty if none): ")
	if err != nil {
		return err
	}

	codePrompt := func(ctx context.Context, sentCode *tg.AuthSentCode) (string, error) {
		return promptLine("Login code: ")
	}

	flow := auth.NewFlow(
		auth.Constant(phone, password, auth.CodeAuthenticatorFunc(codePrompt)),
		auth.SendCodeOptions{},
	)
	if err := flow.Run(ctx, c.Auth()); err != nil {
		return fmt.Errorf("login failed: %w", err)
	}
	return nil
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
