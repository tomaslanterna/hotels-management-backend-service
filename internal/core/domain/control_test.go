package domain

import "testing"

func TestStateOptionsAndAlerts(t *testing.T) {
	cases := []struct {
		opts       StateOptions
		state      ItemState
		allowed    bool
		down       bool
		poolAlerts bool
	}{
		{StatesOnOff, StateOff, true, true, false},
		{StatesInService, StateOutOfService, true, true, false},
		{StatesOkFail, StateOK, true, false, false},
		{StatesOkFail, StateFail, true, true, true},
		{StatesOpenClose, StateOpen, true, false, false},
		{StatesOpenClose, StateClosed, true, false, false},
		{StatesOkFail, StateOpen, false, false, false},
		{StatesOpenClose, StateFail, false, true, true},
		{StatesInService, StateOK, false, false, false},
	}
	for _, c := range cases {
		if got := c.opts.Allows(c.state); got != c.allowed {
			t.Errorf("%s permite %s = %v", c.opts, c.state, got)
		}
		if got := c.state.Down(); got != c.down {
			t.Errorf("%s caído = %v", c.state, got)
		}
		if got := ControlPoolRoutine.Alerts(c.state); got != c.poolAlerts {
			t.Errorf("piscina alerta por %s = %v", c.state, got)
		}
		if got := ControlDailyChecklist.Alerts(c.state); got != c.down {
			t.Errorf("check list alerta por %s = %v", c.state, got)
		}
	}
	if _, err := ParseControlType("pool_routine"); err != nil {
		t.Fatal(err)
	}
}
