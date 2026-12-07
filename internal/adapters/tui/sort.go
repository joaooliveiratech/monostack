package tui

type sortState struct {
	field     int
	ascending bool
}

func (s *sortState) Cycle(maxField int) {
	if maxField <= 0 {
		s.field = 0
		s.ascending = !s.ascending
		return
	}
	if !s.ascending {
		s.ascending = true
		return
	}
	s.field = (s.field + 1) % (maxField + 1)
	s.ascending = false
}

func (s sortState) Field() int      { return s.field }
func (s sortState) Ascending() bool { return s.ascending }

func (m *Model) sortStateForPanel() *sortState {
	switch m.activeTab {
	case panelS3:
		return &m.s3PanelState.sort
	case panelSQS:
		return &m.sqsPanelState.sort
	case panelSNS:
		return &m.snsPanelState.sort
	case panelSecrets:
		return &m.secretsPanelState.sort
	default:
		return nil
	}
}
