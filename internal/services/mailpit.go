package services

import (
	"fmt"
	"path/filepath"

	"github.com/scottzirkel/routa/internal/paths"
	"github.com/scottzirkel/routa/internal/supervisor"
)

const (
	MailpitUnitName = "routa-mailpit.service"
	MailpitWebPort  = "8025"
	MailpitSMTPPort = "1025"
)

func Mailpit() Definition {
	return MailpitWithPorts(MailpitWebPort, MailpitSMTPPort)
}

func MailpitWithPorts(webPort, smtpPort string) Definition {
	return Definition{
		Name:       "mailpit",
		UnitName:   MailpitUnitName,
		BinaryName: "mailpit",
		DataDir:    MailpitDataDir(),
		Spec: func(binary string) (supervisor.Spec, error) {
			return MailpitUnitSpecWithPorts(binary, webPort, smtpPort)
		},
		WriteConfig: EnsureMailpitDataDir,
	}
}

func MailpitWebAddr() string {
	return "127.0.0.1:" + MailpitWebPort
}

func MailpitSMTPAddr() string {
	return "127.0.0.1:" + MailpitSMTPPort
}

func MailpitDataDir() string {
	return filepath.Join(paths.DataDir(), "services", "mailpit")
}

func MailpitDatabasePath() string {
	return filepath.Join(MailpitDataDir(), "mailpit.db")
}

func RenderMailpitUnit(binary string) (string, error) {
	return RenderMailpitUnitWithPorts(binary, MailpitWebPort, MailpitSMTPPort)
}

func RenderMailpitUnitWithPorts(binary, webPort, smtpPort string) (string, error) {
	return renderSpec(MailpitUnitSpecWithPorts(binary, webPort, smtpPort))
}

func MailpitUnitSpecWithPorts(binary, webPort, smtpPort string) (supervisor.Spec, error) {
	if err := ValidateTCPPort("Mailpit web", webPort); err != nil {
		return supervisor.Spec{}, err
	}
	if err := ValidateTCPPort("Mailpit SMTP", smtpPort); err != nil {
		return supervisor.Spec{}, err
	}
	if binary == "" {
		return supervisor.Spec{}, fmt.Errorf("mailpit binary path cannot be empty")
	}
	return supervisor.Spec{
		Name:           MailpitUnitName,
		Description:    "routa Mailpit",
		Exec:           []string{binary, "--listen", "127.0.0.1:" + webPort, "--smtp", "127.0.0.1:" + smtpPort, "--database", MailpitDatabasePath()},
		StopTimeoutSec: 5,
	}, nil
}

func EnsureMailpitDataDir() error {
	return ensureDir(MailpitDataDir())
}
