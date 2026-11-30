package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/scottzirkel/routa/internal/services"
	"github.com/scottzirkel/routa/internal/site"
	"github.com/scottzirkel/routa/internal/supervisor"
)

var mailCmd = &cobra.Command{
	Use:   "mail",
	Short: "Manage routa Mailpit",
}

var mailStartWebPort string
var mailStartSMTPPort string
var mailRestartWebPort string
var mailRestartSMTPPort string

var mailStartCmd = &cobra.Command{
	Use:   "start [on <port>]",
	Short: "Write Mailpit unit and start routa-mailpit",
	Args:  cobra.MaximumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		webPort, smtpPort, err := mailpitPortsFromCommand(cmd, args, mailStartWebPort, mailStartSMTPPort, services.MailpitWebPort, services.MailpitSMTPPort)
		if err != nil {
			return err
		}
		for label, port := range map[string]string{"mailpit web": webPort, "mailpit smtp": smtpPort} {
			if portBound(localhostAddr(port)) && !supervisor.IsActive(services.MailpitUnitName) {
				return portInUseError(localhostAddr(port), label)
			}
		}
		if err := services.Ensure(services.MailpitWithPorts(webPort, smtpPort)); err != nil {
			return err
		}
		if err := supervisor.EnableNow(services.MailpitUnitName); err != nil {
			return fmt.Errorf("start %s: %w", services.MailpitUnitName, err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), mailpitStartedMessage(webPort, smtpPort))
		return nil
	},
}

var mailStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop and disable routa-mailpit",
	RunE: func(cmd *cobra.Command, _ []string) error {
		if err := supervisor.DisableNow(services.MailpitUnitName); err != nil {
			return fmt.Errorf("stop %s: %w", services.MailpitUnitName, err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "stopped %s\n", services.MailpitUnitName)
		return nil
	},
}

var mailRestartCmd = &cobra.Command{
	Use:   "restart [on <port>]",
	Short: "Rewrite Mailpit unit and restart routa-mailpit",
	Args:  cobra.MaximumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		// A restart keeps the ports Mailpit already uses unless new ones
		// are given.
		currentWeb, currentSMTP, err := mailpitConfiguredPorts()
		if err != nil {
			return err
		}
		webPort, smtpPort, err := mailpitPortsFromCommand(cmd, args, mailRestartWebPort, mailRestartSMTPPort, currentWeb, currentSMTP)
		if err != nil {
			return err
		}
		if err := services.Ensure(services.MailpitWithPorts(webPort, smtpPort)); err != nil {
			return err
		}
		if err := supervisor.Restart(services.MailpitUnitName); err != nil {
			return fmt.Errorf("restart %s: %w", services.MailpitUnitName, err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), mailpitRestartedMessage(webPort, smtpPort))
		return nil
	},
}

var mailStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show routa-mailpit systemd status",
	RunE: func(cmd *cobra.Command, _ []string) error {
		webPort, smtpPort, err := mailpitConfiguredPorts()
		if err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), mailpitStatusHeader(webPort, smtpPort))
		return supervisor.Status(services.MailpitUnitName)
	},
}

var mailProxyCmd = &cobra.Command{
	Use:   "proxy [name]",
	Short: "Proxy Mailpit's web UI as <name>.test (default: mail.test)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		link, err := mailpitProxyLink(args)
		if err != nil {
			return err
		}
		s, err := site.Load()
		if err != nil {
			return err
		}
		site.AddLink(s, link)
		return commitAndReload(s, fmt.Sprintf("proxy %s.test -> %s", link.Name, link.Target))
	},
}

func mailpitProxyLink(args []string) (site.Link, error) {
	name := "mail"
	if len(args) == 1 {
		name = args[0]
	}
	normalized, err := normalizeSiteName(name)
	if err != nil {
		return site.Link{}, err
	}
	webPort, _, err := mailpitConfiguredPorts()
	if err != nil {
		return site.Link{}, err
	}
	return site.Link{Name: normalized, Target: localhostAddr(webPort), Secure: true}, nil
}

func mailpitPorts(webPort, smtpPort string) (string, string, error) {
	if webPort == "" {
		webPort = services.MailpitWebPort
	}
	if smtpPort == "" {
		smtpPort = services.MailpitSMTPPort
	}
	if err := services.ValidateTCPPort("Mailpit web", webPort); err != nil {
		return "", "", err
	}
	if err := services.ValidateTCPPort("Mailpit SMTP", smtpPort); err != nil {
		return "", "", err
	}
	return webPort, smtpPort, nil
}

// mailpitPortsFromCommand reads the web and SMTP ports from cmd's flags and
// "on <port>" args, using the fallbacks for any not given.
func mailpitPortsFromCommand(cmd *cobra.Command, args []string, webPort, smtpPort, fallbackWeb, fallbackSMTP string) (string, string, error) {
	if !cmd.Flags().Changed("smtp-port") {
		smtpPort = fallbackSMTP
	}
	_, smtpPort, err := mailpitPorts("", smtpPort)
	if err != nil {
		return "", "", err
	}
	webPort, err = portFromCommand(cmd, args, "port", webPort, fallbackWeb, "Mailpit web")
	if err != nil {
		return "", "", err
	}
	return webPort, smtpPort, nil
}

func mailpitConfiguredPorts() (string, string, error) {
	webPort, smtpPort, err := mailpitPorts("", "")
	if err != nil {
		return "", "", err
	}
	args, err := supervisor.ExecArgs(services.MailpitUnitName)
	if err != nil {
		return webPort, smtpPort, nil
	}
	webPort = execFlagPort(args, "--listen", webPort)
	smtpPort = execFlagPort(args, "--smtp", smtpPort)
	return webPort, smtpPort, nil
}

func mailpitStatusHeader(webPort, smtpPort string) string {
	return fmt.Sprintf("%s listens on web %s and SMTP %s", services.MailpitUnitName, localhostAddr(webPort), localhostAddr(smtpPort))
}

func mailpitStartedMessage(webPort, smtpPort string) string {
	return fmt.Sprintf("started %s on web %s and SMTP %s", services.MailpitUnitName, localhostAddr(webPort), localhostAddr(smtpPort))
}

func mailpitRestartedMessage(webPort, smtpPort string) string {
	return fmt.Sprintf("restarted %s on web %s and SMTP %s", services.MailpitUnitName, localhostAddr(webPort), localhostAddr(smtpPort))
}

func init() {
	mailStartCmd.Flags().StringVar(&mailStartWebPort, "port", "", "Mailpit web UI TCP port")
	mailStartCmd.Flags().StringVar(&mailStartSMTPPort, "smtp-port", "", "Mailpit SMTP TCP port")
	mailRestartCmd.Flags().StringVar(&mailRestartWebPort, "port", "", "Mailpit web UI TCP port")
	mailRestartCmd.Flags().StringVar(&mailRestartSMTPPort, "smtp-port", "", "Mailpit SMTP TCP port")
	mailCmd.AddCommand(mailStartCmd, mailStopCmd, mailRestartCmd, mailStatusCmd, mailProxyCmd)
	rootCmd.AddCommand(mailCmd)
}
