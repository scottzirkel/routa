package cmd

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/services"
)

func TestMailpitProxyLinkDefaultsToMailTest(t *testing.T) {
	link, err := mailpitProxyLink(nil)
	if err != nil {
		t.Fatal(err)
	}

	if link.Name != "mail" || link.Target != services.MailpitWebAddr() || !link.Secure {
		t.Fatalf("link = %#v", link)
	}
}

func TestMailpitProxyLinkAcceptsCustomName(t *testing.T) {
	link, err := mailpitProxyLink([]string{"inbox.test"})
	if err != nil {
		t.Fatal(err)
	}

	if link.Name != "inbox" || link.Target != services.MailpitWebAddr() || !link.Secure {
		t.Fatalf("link = %#v", link)
	}
}

func TestMailpitProxyLinkUsesConfiguredWebPort(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	unit := `[Service]
ExecStart=/usr/bin/mailpit --listen 127.0.0.1:8026 --smtp 127.0.0.1:1026 --database /tmp/mailpit.db
`
	writeFile(t, filepath.Join(paths.SystemdUserDir(), services.MailpitUnitName), unit)

	link, err := mailpitProxyLink([]string{"inbox.test"})
	if err != nil {
		t.Fatal(err)
	}
	if link.Name != "inbox" || link.Target != "127.0.0.1:8026" || !link.Secure {
		t.Fatalf("link = %#v", link)
	}
}

func TestMailpitPortsFromCommandAcceptsOnAlias(t *testing.T) {
	setFlag(t, mailStartCmd, "smtp-port", "1026")
	webPort, smtpPort, err := mailpitPortsFromCommand(mailStartCmd, []string{"on", "8026"}, "", "1026", services.MailpitWebPort, services.MailpitSMTPPort)
	if err != nil {
		t.Fatal(err)
	}
	if webPort != "8026" || smtpPort != "1026" {
		t.Fatalf("ports = %q, %q", webPort, smtpPort)
	}
}

func TestMailpitPortsFromCommandKeepsFallbacksForPortsNotGiven(t *testing.T) {
	setFlag(t, mailRestartCmd, "port", "8027")
	webPort, smtpPort, err := mailpitPortsFromCommand(mailRestartCmd, nil, "8027", "", "8026", "1026")
	if err != nil {
		t.Fatal(err)
	}
	if webPort != "8027" || smtpPort != "1026" {
		t.Fatalf("ports = %q, %q, want 8027 and the saved SMTP port 1026", webPort, smtpPort)
	}

	webPort, smtpPort, err = mailpitPortsFromCommand(mailStartCmd, nil, "", "", "8026", "1026")
	if err != nil {
		t.Fatal(err)
	}
	if webPort != "8026" || smtpPort != "1026" {
		t.Fatalf("ports with no flags = %q, %q", webPort, smtpPort)
	}
}

// setFlag sets one of cmd's flags for the test and clears it afterwards.
func setFlag(t *testing.T, cmd *cobra.Command, name, value string) {
	t.Helper()
	f := cmd.Flags().Lookup(name)
	old := f.Value.String()
	if err := cmd.Flags().Set(name, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = f.Value.Set(old)
		f.Changed = false
	})
}

func TestMailpitConfiguredPortsReadCustomUnit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	unit := `[Service]
ExecStart=/usr/bin/mailpit --listen 127.0.0.1:8026 --smtp 127.0.0.1:1026 --database /tmp/mailpit.db
`
	writeFile(t, filepath.Join(paths.SystemdUserDir(), services.MailpitUnitName), unit)

	webPort, smtpPort, err := mailpitConfiguredPorts()
	if err != nil {
		t.Fatal(err)
	}
	if webPort != "8026" || smtpPort != "1026" {
		t.Fatalf("ports = %q, %q", webPort, smtpPort)
	}
}

func TestMailpitStatusHeaderIncludesWebAndSMTPAddrs(t *testing.T) {
	got := mailpitStatusHeader("8026", "1026")
	for _, want := range []string{
		services.MailpitUnitName,
		"web 127.0.0.1:8026",
		"SMTP 127.0.0.1:1026",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("header missing %q: %s", want, got)
		}
	}
}

func TestMailpitLifecycleMessagesIncludeWebAndSMTPAddrs(t *testing.T) {
	for _, got := range []string{
		mailpitStartedMessage("8026", "1026"),
		mailpitRestartedMessage("8026", "1026"),
	} {
		for _, want := range []string{
			services.MailpitUnitName,
			"web 127.0.0.1:8026",
			"SMTP 127.0.0.1:1026",
		} {
			if !strings.Contains(got, want) {
				t.Fatalf("message missing %q: %s", want, got)
			}
		}
	}
}
