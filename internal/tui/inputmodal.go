package tui

import (
	tea "charm.land/bubbletea/v2"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// testResultShown reports whether a finished connection test waits to be read and closed.
func (m *Model) testResultShown() bool {
	return !m.testing && m.testClass != "" && m.testScreen()
}

// testScreen reports whether the current screen is one a connection test runs from.
func (m *Model) testScreen() bool {
	switch m.screen {
	case screenList:
		return m.section == sectionConnections
	case screenSummary:
		return m.wizard != nil && m.wizard.saved != ""
	}
	return false
}

// testAsks is the question about an own device that a connection test led to, else its result.
func (m *Model) testAsks() (ask, bool) {
	switch {
	case m.device != nil && m.testScreen():
		return m.deviceAsk(), true
	case m.testResultShown():
		return m.testAsk(), true
	}
	return ask{}, false
}

// testAsk is the result of a connection test as a notice under the name of the connection: the result line
// and, where it helps, the provider guide. Enter and esc close it; every other key waits behind it.
func (m *Model) testAsk() ask {
	line, failed, guide := m.testResult()
	style := kittui.StyleText
	if failed {
		style = kittui.StyleFail
	}
	details := []kittui.DialogLine{{Text: line, Style: style}}
	if guide != "" {
		details = append(details, kittui.DialogLine{Text: tr(tDocGuide), Style: kittui.StyleHint},
			kittui.DialogLine{Text: guide, Style: kittui.StyleHint})
	}
	return ask{title: tConnTestTitle, question: m.testName, details: details, notice: true, keep: actEnter,
		answers: []kittui.Answer{{Action: actEnter, Label: hintLabelID("{enter} or {back} close")},
			{Action: actBack, Label: hintLabelID("{enter} or {back} close")}}}
}

// answerTest closes the result of a connection test, or answers the question it led to.
func (m *Model) answerTest(act action) tea.Cmd {
	if m.device != nil {
		return m.answerDevice(act)
	}
	if act == actEnter || act == actBack {
		m.testClass = ""
	}
	return nil
}
