package metrics

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// listen starts a local UDP listener and returns a collector that sends to it.
func listen(t *testing.T) (net.PacketConn, *graphiteMetrics) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("cannot listen: %v", err)
	}
	t.Cleanup(func() { pc.Close() })

	return pc, &graphiteMetrics{
		graphiteHost: "127.0.0.1",
		port:         pc.LocalAddr().(*net.UDPAddr).Port,
	}
}

// receive reads n datagrams and returns them in the order they arrived.
func receive(t *testing.T, pc net.PacketConn, n int) []string {
	t.Helper()
	assert.Nil(t, pc.SetReadDeadline(time.Now().Add(5*time.Second)))
	datagrams := []string{}
	buf := make([]byte, 1024)
	for i := 0; i < n; i++ {
		size, _, err := pc.ReadFrom(buf)
		if err != nil {
			t.Fatalf("datagram %d: %v", i+1, err)
		}
		datagrams = append(datagrams, string(buf[:size]))
	}
	return datagrams
}

func TestGraphiteSendsOneDatagramPerMetric(t *testing.T) {
	tests := []struct {
		name     string
		exitCode int
		err      error
		result   string
	}{
		{name: "success", exitCode: 0, err: nil, result: "ok"},
		{name: "exit code", exitCode: 1, err: nil, result: "ko"},
		{name: "error", exitCode: 0, err: errors.New("boom"), result: "ko"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pc, m := listen(t)
			assert.Nil(t, m.Collect(5, "repo", "pkg", "group", "name"))
			assert.Nil(t, m.Send(tt.exitCode, tt.err))

			datagrams := receive(t, pc, 3)
			ts := m.StartTimestamp.Unix()
			assert.Regexp(t, regexp.MustCompile(fmt.Sprintf(`^devtools\.cdt\.pkg\.group\.name\.5\.duration \d+ %d\n$`, ts)), datagrams[0])
			assert.Equal(t, fmt.Sprintf("devtools.cdt.pkg.group.name.5.count 1 %d\n", ts), datagrams[1])
			assert.Equal(t, fmt.Sprintf("devtools.cdt.pkg.group.name.5.%s 1 %d\n", tt.result, ts), datagrams[2])
		})
	}
}

func TestGraphiteCollectRejectsAnUnknownCommand(t *testing.T) {
	m := NewGraphiteMetricsCollector("127.0.0.1")
	assert.NotNil(t, m.Collect(5, "repo", "pkg", "", "name"))
}
