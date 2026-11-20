package sensors

import (
	"errors"
	"testing"
	"time"
)

// fakeDevice reads what its script says, one entry per read.
type fakeDevice struct {
	script *[]error
	closed *int
}

func (d fakeDevice) read() (sample, error) {
	err := (*d.script)[0]
	*d.script = (*d.script)[1:]
	return sample{v: 42, max: 50}, err
}

func (d fakeDevice) close() { *d.closed++ }

func TestSupervisorReopensAfterFailuresWithGrowingWaits(t *testing.T) {
	broken := errors.New("D3DKMTQueryAdapterInfo: 0xC000000D")
	reads := []error{nil, broken, nil}
	opens, closed := 0, 0
	openErr := []error{nil, errors.New("no adapter"), nil}
	s := newSupervisor(func() (device, error) {
		err := openErr[0]
		openErr = openErr[1:]
		opens++
		if err != nil {
			return nil, err
		}
		return fakeDevice{&reads, &closed}, nil
	}, 0)
	t0 := time.Unix(0, 0)

	if _, v := s.read(t0); !v.OK || v.V != 42 {
		t.Fatalf("first read %+v", v)
	}
	// The driver went away under the open device: closed, value missing.
	if _, v := s.read(t0.Add(time.Second)); v.OK || v.Reason != broken.Error() || closed != 1 {
		t.Fatalf("broken read %+v closed=%d", v, closed)
	}
	// Within the first wait (2 s) nothing is opened.
	if _, v := s.read(t0.Add(2 * time.Second)); v.OK || opens != 1 {
		t.Fatalf("read during wait %+v opens=%d", v, opens)
	}
	// After it, the open fails: the next wait is longer (5 s).
	if _, v := s.read(t0.Add(3 * time.Second)); v.OK || v.Reason != "no adapter" || opens != 2 {
		t.Fatalf("failed reopen %+v", v)
	}
	if _, v := s.read(t0.Add(7 * time.Second)); v.OK || opens != 2 {
		t.Fatalf("read during second wait %+v opens=%d", v, opens)
	}
	// The new driver is there: the source reads again and the waits reset.
	if _, v := s.read(t0.Add(8 * time.Second)); !v.OK || opens != 3 || s.failures != 0 {
		t.Fatalf("recovered read %+v opens=%d failures=%d", v, opens, s.failures)
	}
}

func TestSupervisorRefreshesAWorkingDevice(t *testing.T) {
	reads := []error{nil, nil, nil}
	opens, closed := 0, 0
	s := newSupervisor(func() (device, error) {
		opens++
		return fakeDevice{&reads, &closed}, nil
	}, time.Minute)
	t0 := time.Unix(0, 0)
	s.read(t0)
	s.read(t0.Add(59 * time.Second))
	if opens != 1 || closed != 0 {
		t.Fatalf("reopened early: opens=%d closed=%d", opens, closed)
	}
	if _, v := s.read(t0.Add(time.Minute)); !v.OK || opens != 2 || closed != 1 {
		t.Fatalf("refresh: %+v opens=%d closed=%d", v, opens, closed)
	}
}

func TestSupervisorWarmingUpIsNotAFailure(t *testing.T) {
	reads := []error{errWarmingUp, nil}
	closed := 0
	s := newSupervisor(func() (device, error) { return fakeDevice{&reads, &closed}, nil }, 0)
	t0 := time.Unix(0, 0)
	if _, v := s.read(t0); v.OK || closed != 0 || s.failures != 0 {
		t.Fatalf("warming up %+v closed=%d", v, closed)
	}
	if _, v := s.read(t0.Add(time.Second)); !v.OK {
		t.Fatalf("second read %+v", v)
	}
}

func TestUsageTracker(t *testing.T) {
	var u usageTracker
	if v := u.advance(cpuTimes{idle: 100, busyAndIdle: 1000}); v.OK {
		t.Fatalf("first %+v", v)
	}
	// 400 of 1000 ticks idle: 60 % in use.
	if v := u.advance(cpuTimes{idle: 500, busyAndIdle: 2000}); !v.OK || v.V != 60 {
		t.Fatalf("second %+v", v)
	}
	// No time passed: no figure rather than a division by zero.
	if v := u.advance(cpuTimes{idle: 500, busyAndIdle: 2000}); v.OK {
		t.Fatalf("still %+v", v)
	}
}

func TestMemPercent(t *testing.T) {
	r := Reading{MemUsed: 1, MemTotal: 4}
	if r.MemPercent() != 25 {
		t.Fatal(r.MemPercent())
	}
	if (Reading{}).MemPercent() != 0 {
		t.Fatal("zero total")
	}
}

func TestCoreTemperatureDecoding(t *testing.T) {
	tj, ok := tjMax(0x00640000) // TjMax 100
	if !ok || tj != 100 {
		t.Fatalf("tjMax %v %v", tj, ok)
	}
	if _, ok := tjMax(0); ok {
		t.Fatal("zero TjMax accepted")
	}
	// Valid, 49 degrees below TjMax.
	if c, ok := coreTemperature(0x88310000, tj); !ok || c != 51 {
		t.Fatalf("core %v %v", c, ok)
	}
	// Reading-valid bit clear.
	if _, ok := coreTemperature(0x08310000, tj); ok {
		t.Fatal("invalid reading accepted")
	}
	s, ok := summarize([]float64{50, 52, 60, 46})
	if !ok || s.v != 52 || s.max != 60 {
		t.Fatalf("summary %+v", s)
	}
	if _, ok := summarize(nil); ok {
		t.Fatal("empty summary")
	}
}
