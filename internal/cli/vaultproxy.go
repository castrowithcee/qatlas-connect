package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/castrowithcee/qatlas-connect/internal/config"
	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

var proxyFlagNames = []string{"proxy", "proxy-exceptions", "environment-proxy"}

var errNoProxySettings = errors.New("--proxy, --proxy-exceptions and --environment-proxy exist only on macOS and " +
	"Windows; on this system the proxy of the environment applies")

const vaultProxyLong = "\n\nOn macOS and Windows, calls with a secret of the vault do not use the proxy of the environment.\n" +
	"--proxy names your own proxy (http, https or socks5; an empty value removes it and its exceptions),\n" +
	"--proxy-exceptions the addresses it is not used for, written like NO_PROXY, and --environment-proxy\n" +
	"allows the proxy of the environment again (=false blocks it). --proxy and --environment-proxy exclude\n" +
	"each other. A password in the proxy address is never shown, but stays in the shell history."

// addProxyFlags declares the proxy flags. They are declared everywhere, so that another system refuses them
// with a reason, and hidden there.
func addProxyFlags(cmd *cobra.Command) {
	cmd.Flags().String("proxy", "", "your own proxy for calls with a vault secret; \"\" removes it")
	cmd.Flags().String("proxy-exceptions", "", "addresses the proxy is not used for, written like NO_PROXY")
	cmd.Flags().Bool("environment-proxy", false, "let calls with a vault secret use the proxy of the environment; "+
		"--environment-proxy=false blocks it")
	if config.VaultProxyApplies() {
		cmd.Long += vaultProxyLong
		return
	}
	for _, name := range proxyFlagNames {
		_ = cmd.Flags().MarkHidden(name)
	}
}

func refuseProxyFlags(flags *pflag.FlagSet) error {
	for _, name := range proxyFlagNames {
		if flags.Changed(name) && !config.VaultProxyApplies() {
			return &UsageError{errNoProxySettings}
		}
	}
	return nil
}

// applyProxyFlags sets in s every proxy setting a flag was given for and reports whether there was one.
// Removing the proxy removes its exceptions too.
func applyProxyFlags(flags *pflag.FlagSet, s *vault.Settings) bool {
	if flags.Changed("proxy") {
		address, _ := flags.GetString("proxy")
		s.Proxy = strings.TrimSpace(address)
		if s.Proxy == "" {
			s.ProxyExceptions = ""
		}
	}
	if flags.Changed("proxy-exceptions") {
		s.ProxyExceptions, _ = flags.GetString("proxy-exceptions")
	}
	if flags.Changed("environment-proxy") {
		s.EnvironmentProxy, _ = flags.GetBool("environment-proxy")
	}
	return flags.Changed("proxy") || flags.Changed("proxy-exceptions") || flags.Changed("environment-proxy")
}

func printProxySettings(c *cobra.Command, s vault.Settings) {
	if !config.VaultProxyApplies() {
		return
	}
	proxy, exceptions, environment := "none", "none", "off"
	if s.Proxy != "" {
		proxy = s.ShownProxy()
	}
	if s.ProxyExceptions != "" {
		exceptions = s.ProxyExceptions
	}
	if s.EnvironmentProxy {
		environment = "on (calls with a vault secret use the proxy the environment names)"
	}
	fmt.Fprintf(c.OutOrStdout(), "proxy: %s\nproxy exceptions: %s\nenvironment proxy: %s\n", proxy, exceptions, environment)
}
