package services

import (
	"fmt"
	"path/filepath"

	"github.com/scottzirkel/routa/internal/recipe"
	"github.com/scottzirkel/routa/internal/supervisor"
)

const (
	MailpitUnitName = "routa-mailpit.service"
	MailpitWebPort  = "8025"
	MailpitSMTPPort = "1025"
)

func mailpitRecipe() *recipe.Recipe { return recipe.MustBuiltin("mailpit") }

func MailpitWebAddr() string {
	return "127.0.0.1:" + MailpitWebPort
}

func MailpitSMTPAddr() string {
	return "127.0.0.1:" + MailpitSMTPPort
}

func MailpitDataDir() string {
	return mailpitRecipe().DataDir(recipe.Instance{})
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
	return recipeSpec("mailpit", recipe.Instance{Binary: binary, Ports: map[string]string{"web": webPort, "smtp": smtpPort}})
}

// EnsureMailpit gets Mailpit ready to start on its web and SMTP ports.
func EnsureMailpit(webPort, smtpPort string) error {
	return EnsureInstance(mailpitRecipe(), recipe.Instance{Ports: map[string]string{"web": webPort, "smtp": smtpPort}})
}
