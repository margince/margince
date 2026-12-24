// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailer

import (
	"bufio"
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/smtp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/testsmtp"
)

const submissionHost = "smtp.example.test"

// submissionTo builds a Submission that names submissionHost and reaches relay
// on loopback, so certificate checks run against the name a member typed.
func submissionTo(t *testing.T, relay *testsmtp.Relay, pool *x509.CertPool, implicit bool) Submission {
	t.Helper()
	host, port := relay.Address(t)
	return Submission{
		Host: submissionHost, Port: port, Username: "ada@example.test", Password: "app-password",
		ImplicitTLS: implicit, HelloName: "example.test", RootCAs: pool,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, net.JoinHostPort(host, strconv.Itoa(port)))
		},
	}
}

func TestASubmissionLogsInOverTLSAndAddressesEveryRecipient(t *testing.T) {
	for _, implicit := range []bool{true, false} {
		t.Run("implicit="+strconv.FormatBool(implicit), func(t *testing.T) {
			serverTLS, pool := testsmtp.SelfSigned(t, submissionHost)
			relay := testsmtp.StartWith(t, testsmtp.Options{
				TLS: serverTLS, ImplicitTLS: implicit, Username: "ada@example.test", Password: "app-password",
			})
			s := submissionTo(t, relay, pool, implicit)

			rcpts := []string{"to@example.test", "cc@example.test", "bcc@example.test"}
			if err := s.Submit(context.Background(), "ada@example.test", rcpts, []byte("Subject: hi\r\n\r\nbody\r\n")); err != nil {
				t.Fatalf("Submit: %v", err)
			}
			if !relay.Secured() {
				t.Error("the exchange ran in cleartext")
			}
			if got := relay.Recipients(); !slices.Equal(got, rcpts) {
				t.Errorf("recipients = %v, want %v", got, rcpts)
			}
		})
	}
}

// A certificate no trusted authority signed is refused before the password
// goes out.
func TestASubmissionRefusesAnUntrustedCertificate(t *testing.T) {
	serverTLS, _ := testsmtp.SelfSigned(t, submissionHost)
	relay := testsmtp.StartWith(t, testsmtp.Options{TLS: serverTLS, ImplicitTLS: true, Username: "ada@example.test", Password: "app-password"})
	s := submissionTo(t, relay, x509.NewCertPool(), true)

	err := s.Check(context.Background())
	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); !ok {
		t.Fatalf("Check = %v, want the certificate refused", err)
	}
}

func TestASubmissionReportsARefusedLoginAsSuch(t *testing.T) {
	serverTLS, pool := testsmtp.SelfSigned(t, submissionHost)
	relay := testsmtp.StartWith(t, testsmtp.Options{TLS: serverTLS, Username: "ada@example.test", Password: "another"})
	s := submissionTo(t, relay, pool, false)

	err := s.Check(context.Background())
	if !errors.Is(err, ErrCredentialsRefused) {
		t.Fatalf("Check = %v, want ErrCredentialsRefused", err)
	}
}

// A connection lost during the login says nothing about the password, so it is
// not reported as a refusal, which would stop the retry.
func TestALoginCutOffByTheConnectionIsNotARefusal(t *testing.T) {
	server, conn := net.Pipe()
	served := make(chan error, 1)
	go func() {
		defer func() { served <- server.Close() }()
		if _, err := server.Write([]byte("220 ready\r\n")); err != nil {
			return
		}
		lines := bufio.NewScanner(server)
		for lines.Scan() && !strings.HasPrefix(lines.Text(), "AUTH") {
			if _, err := server.Write([]byte("250-localhost\r\n250 AUTH PLAIN\r\n")); err != nil {
				return
			}
		}
	}()
	s := Submission{
		Host: "localhost", Port: 587, Username: "ada@example.test", Password: "app-password",
		Dial: func(context.Context, string, string) (net.Conn, error) { return conn, nil },
	}

	err := s.Check(context.Background())
	if err == nil || errors.Is(err, ErrCredentialsRefused) {
		t.Fatalf("Check = %v, want a failure that is no refusal", err)
	}
	if !strings.Contains(err.Error(), "login did not finish") {
		t.Errorf("Check = %v, want it to fail during the login", err)
	}
	if err := <-served; err != nil {
		t.Errorf("closing the server: %v", err)
	}
}

// A server reached by name that offers no STARTTLS is refused: the login
// would cross the network in cleartext.
func TestASubmissionRefusesCleartextOffLoopback(t *testing.T) {
	relay := testsmtp.StartWith(t, testsmtp.Options{})
	s := submissionTo(t, relay, nil, false)

	if err := s.Check(context.Background()); err == nil {
		t.Fatal("a server without STARTTLS took a login in cleartext")
	}
}

// A server that offers LOGIN and not PLAIN, as Azure Communication Services
// does, gets a LOGIN. It would refuse AUTH PLAIN with 504 5.7.4.
func TestASubmissionLogsInWithLOGINWhenTheServerOffersNoPLAIN(t *testing.T) {
	serverTLS, pool := testsmtp.SelfSigned(t, submissionHost)
	relay := testsmtp.StartWith(t, testsmtp.Options{
		TLS: serverTLS, Username: "ada@example.test", Password: "app-password", LoginOnly: true,
	})
	s := submissionTo(t, relay, pool, false)

	if err := s.Submit(context.Background(), "ada@example.test", []string{"to@example.test"}, []byte("Subject: hi\r\n\r\nbody\r\n")); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if got := relay.Recipients(); !slices.Equal(got, []string{"to@example.test"}) {
		t.Errorf("recipients = %v, want the one recipient", got)
	}
}

func TestARefusedLOGINIsReportedAsRefusedCredentials(t *testing.T) {
	serverTLS, pool := testsmtp.SelfSigned(t, submissionHost)
	relay := testsmtp.StartWith(t, testsmtp.Options{
		TLS: serverTLS, Username: "ada@example.test", Password: "another", LoginOnly: true,
	})
	s := submissionTo(t, relay, pool, false)

	err := s.Check(context.Background())
	if !errors.Is(err, ErrCredentialsRefused) {
		t.Fatalf("Check = %v, want ErrCredentialsRefused", err)
	}
}

// LOGIN sends the password only to the relay's host, over TLS, and only when
// the server asks for it.
func TestLOGINGuardsThePassword(t *testing.T) {
	a := loginAuth{username: "ada@example.test", password: "app-password", host: submissionHost}
	if _, _, err := a.Start(&smtp.ServerInfo{Name: submissionHost}); err == nil {
		t.Error("LOGIN started over cleartext off loopback")
	}
	if _, _, err := a.Start(&smtp.ServerInfo{Name: "other.example.test", TLS: true}); err == nil {
		t.Error("LOGIN started with another host")
	}
	if got, err := a.Next([]byte("Password:"), true); err != nil || string(got) != "app-password" {
		t.Errorf("Next(Password:) = %q, %v", got, err)
	}
	if got, err := a.Next([]byte("Token:"), true); err == nil {
		t.Errorf("Next(Token:) = %q, want a refusal", got)
	}
}
