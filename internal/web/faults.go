package web

import (
	"time"

	"github.com/castrowithcee/qatlas-connect/internal/config"
)

// WithFaults adds to text, a cell of the overview, what is wrong with the entry it describes.
func WithFaults(cfg *config.Config, section, name, text string) string {
	faults := cfg.EntryFaults(section, name)
	if len(faults) == 0 {
		return text
	}
	return text + " (faulty: " + config.FaultText(faults) + ")"
}

// credentialTypeText is the type of a credential as its row shows it, with its faults.
func credentialTypeText(cfg *config.Config, name string) string {
	return WithFaults(cfg, config.SectionCredentials, name, cfg.Credentials[name].Type)
}

// connectionStateText reads the state of a saved connection, with the fault that locks it.
func connectionStateText(cfg *config.Config, name string, now time.Time) string {
	if faults := cfg.ConnectionFaults(name); len(faults) > 0 {
		return "faulty, locked until corrected in qconnect tui: " + config.FaultText(faults)
	}
	return stateText(cfg.Connections[name].Off(now))
}

// faultNotice puts the faults of the connection ahead of the notice of its page.
func faultNotice(cfg *config.Config, name, notice string) string {
	if !cfg.Faulty(name) {
		return notice
	}
	return connectionStateText(cfg, name, time.Time{}) + ". " + notice
}
