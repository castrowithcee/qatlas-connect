package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/castrowithcee/qatlas-connect/internal/vault"
)

// errSettingsNeedEncryption refuses the settings of a vault without a passphrase.
var errSettingsNeedEncryption = errors.New("the idle timeout, the maximum unlock time, the admin session timeout and the log " +
	"retention are stored in an encrypted vault: without a passphrase nobody could manage them; run " +
	"'qconnect vault encrypt' first")

// errRetentionNeeded is the refusal to replace an untrusted settings.age without a stated retention: the
// safe settings never truncate a log, so a retention would have to be invented, and a retention deletes data.
var errRetentionNeeded = errors.New("settings.age is not understood; set --retention-days with the new " +
	"values, since replacing it must not choose how many days of log history are kept")

func newVaultSettingsCommand(opts *Options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "settings",
		Short: "Show or set the vault's idle timeout, maximum unlock time, admin session timeout, and log retention",
		Long: "The idle timeout is how long a vault process that holds the vault unlocked does so without a call\n" +
			"before it locks itself (12h unless set). The admin session timeout is how long a proven passphrase\n" +
			"keeps authorising managing actions without activity (10m unless set); 0s asks for the passphrase on\n" +
			"every managing action. The log retention is how many days of the invocation log are kept (90\n" +
			"unless set); an older day is removed on the next invoke. The maximum unlock time is how long the\n" +
			"vault stays unlocked at most, counted from the unlock and independent of calls; it is off unless\n" +
			"set, and 0s turns it off. Durations are Go durations such as 12h or 30m.\n\n" +
			"Without a flag the command shows the five values; with --idle-timeout, --max-unlock,\n" +
			"--admin-timeout, --retention-days, or --keep-unlocked it sets exactly those and keeps the others, including the\n" +
			"update behaviour of 'qconnect vault handover'. The idle timeout and the retention must be positive\n" +
			"and the admin session and maximum unlock timeouts must not be negative; nothing is written for an\n" +
			"invalid value.\n\n" +
			"The settings are stored authenticated inside the encrypted vault as settings.age, never in\n" +
			"config.yaml, so only a person with the passphrase can change them. A settings.age that was not\n" +
			"written by this vault, or is not understood, shows the safe values (updates lock the vault, every\n" +
			"managing action asks for the passphrase, no log is truncated) in a warning, and setting then\n" +
			"replaces it and needs --retention-days. Both forms need an interactive terminal and ask for the\n" +
			"passphrase every time, like every 'vault' command but status, unlock, and lock; without a terminal\n" +
			"they fail with admin-required, with a wrong passphrase with usage, before anything is read or\n" +
			"written. A vault without a passphrase has no place for the settings and is refused.\n" +
			"'qconnect vault passphrase' keeps the settings.\n\n" +
			"--keep-unlocked keeps the vault unlocked across restarts: a call that finds no vault process opens\n" +
			"the vault with a machine key stored on this device, and the idle timeout and the maximum unlock\n" +
			"time do not apply. It is off unless set, turning it on needs the passphrase and a yes to the\n" +
			"warning, and managing actions still ask for the passphrase. 'qconnect vault lock' removes the\n" +
			"machine key: the vault then stays locked until the passphrase is given, also after a restart.",
		Args: noArgs,
		RunE: func(c *cobra.Command, _ []string) error { return runVaultSettings(c, opts) },
	}
	cmd.Flags().Duration("idle-timeout", 0, "idle time before the vault locks itself")
	cmd.Flags().Duration("max-unlock", 0, "longest time the vault stays unlocked, counted from the unlock; 0s turns it off")
	cmd.Flags().Duration("admin-timeout", 0, "idle time of an admin session; 0s asks every time")
	cmd.Flags().Int("retention-days", 0, "days of the invocation log to keep")
	cmd.Flags().Bool("keep-unlocked", false, "open the vault with a machine key after a restart until it is locked; "+
		"--keep-unlocked=false turns it off")
	addProxyFlags(cmd)
	return cmd
}

func runVaultSettings(c *cobra.Command, opts *Options) error {
	flags := c.Flags()
	setting, err := checkSettingFlags(flags)
	if err != nil {
		return err
	}
	proof, err := requireAdmin(opts)
	if err != nil {
		return err
	}
	v, err := vaultOf(opts)
	if err != nil {
		return err
	}
	state, err := v.State()
	if err != nil {
		return classifyUserError(err)
	}
	if state != vault.StateUnlocked {
		return &UsageError{errSettingsNeedEncryption}
	}
	current, err := v.Settings()
	untrusted := errors.Is(err, vault.ErrSettingsUntrusted)
	if err != nil && !untrusted {
		return classifyUserError(err)
	}
	if !setting {
		if untrusted {
			printNote(c, "warning: "+err.Error())
		}
		printSettings(c, current)
		return nil
	}
	if untrusted && !flags.Changed("retention-days") {
		return &UsageError{errRetentionNeeded}
	}
	if untrusted {
		// The safe settings never truncate; every value not given stays as safe as it was.
		current.RetentionDays = 0
	}
	shown := current
	applySettingFlags(flags, &current)
	if err := acceptSettings(c, shown, current); err != nil {
		return err
	}
	note, err := vaultService(opts, nil, v).SetVaultSettings(contextOrBackground(c.Context()), proof, v, shown, current,
		"because the vault is no longer kept unlocked",
		"run 'qconnect vault unlock' to unlock it again with the passphrase")
	if err != nil {
		return classifyUserError(err)
	}
	defer printNote(c, withQatlasPrefix(note))
	if stored, err := v.Settings(); err == nil {
		current = stored
	}
	printSettings(c, current)
	return nil
}

// checkSettingFlags reports whether a setting flag was given and refuses, before the passphrase is asked for,
// a flag this system does not have and a value that is invalid on its own.
func checkSettingFlags(flags *pflag.FlagSet) (bool, error) {
	if err := refuseProxyFlags(flags); err != nil {
		return false, err
	}
	probe := vault.DefaultSettings()
	setting := applySettingFlags(flags, &probe)
	// Exceptions given alone belong to the proxy the vault already holds, unknown until it is read.
	if flags.Changed("proxy-exceptions") && !flags.Changed("proxy") {
		probe.Proxy = "http://proxy.invalid"
	}
	if err := probe.Validate(); setting && err != nil {
		return false, &UsageError{err}
	}
	return setting, nil
}

// acceptSettings refuses a combination of values that cannot be stored and asks before the vault is newly kept
// unlocked.
func acceptSettings(c *cobra.Command, shown, next vault.Settings) error {
	if err := next.Validate(); err != nil {
		return &UsageError{err}
	}
	if next.KeepUnlocked && !shown.KeepUnlocked && !confirmKeepUnlocked(c) {
		return &UsageError{errKeepUnlockedDeclined}
	}
	return nil
}

// applySettingFlags sets in s every setting a flag was given for and reports whether there was one.
func applySettingFlags(flags *pflag.FlagSet, s *vault.Settings) bool {
	set := applyProxyFlags(flags, s)
	for _, name := range []string{"idle-timeout", "max-unlock", "admin-timeout", "retention-days", "keep-unlocked"} {
		if !flags.Changed(name) {
			continue
		}
		set = true
		switch name {
		case "idle-timeout":
			s.IdleTimeout, _ = flags.GetDuration(name)
		case "max-unlock":
			s.MaxUnlock, _ = flags.GetDuration(name)
		case "admin-timeout":
			s.AdminTimeout, _ = flags.GetDuration(name)
		case "retention-days":
			s.RetentionDays, _ = flags.GetInt(name)
		case "keep-unlocked":
			s.KeepUnlocked, _ = flags.GetBool(name)
		}
	}
	return set
}

func printSettings(c *cobra.Command, s vault.Settings) {
	fmt.Fprintf(c.OutOrStdout(), "idle timeout: %s\nmax unlock: %s\nadmin timeout: %s\nretention days: %d\n"+
		"keep unlocked: %s\n", vault.FormatTimeout(s.IdleTimeout), vault.FormatTimeout(s.MaxUnlock),
		vault.FormatTimeout(s.AdminTimeout), s.RetentionDays, keepUnlockedText(s.KeepUnlocked))
	printProxySettings(c, s)
}
