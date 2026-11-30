package metrics

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"
)

const (
	graphitePort = 3341
)

type graphiteMetrics struct {
	graphiteHost   string
	port           int
	PkgName        string
	CmdName        string
	SubCmdName     string
	StartTimestamp time.Time
	UserPartition  uint8
}

func NewGraphiteMetricsCollector(host string) Metrics {
	return &graphiteMetrics{
		graphiteHost: host,
		port:         graphitePort,
	}
}

func (metrics *graphiteMetrics) Collect(uid uint8, repo, pkg, group, name string) error {
	if group == "" {
		return fmt.Errorf("unknown command")
	}

	metrics.PkgName = pkg
	metrics.CmdName = group
	metrics.SubCmdName = name
	metrics.StartTimestamp = time.Now()
	metrics.UserPartition = uid

	return nil
}

// Send writes the metrics in the Graphite plaintext format
// ("<path> <value> <timestamp>\n"), one UDP datagram per metric.
func (metrics *graphiteMetrics) Send(cmdExitCode int, cmdError error) error {
	duration := time.Now().UnixNano() - metrics.StartTimestamp.UnixNano()
	// Same address format as graphite-golang, so a host written as "[::1]" keeps working.
	addr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", metrics.graphiteHost, metrics.port))
	if err != nil {
		return fmt.Errorf("cannot create the graphite client: %v", err)
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return fmt.Errorf("cannot create the graphite client: %v", err)
	}
	defer conn.Close()

	result := "ok"
	if cmdError != nil || cmdExitCode != 0 {
		result = "ko"
	}

	lines := []struct{ name, value string }{
		{"duration", strconv.FormatInt(duration, 10)},
		{"count", "1"},
		{result, "1"},
	}

	prefix := metrics.prefix()
	timestamp := metrics.StartTimestamp.Unix()
	var errs []error
	for _, line := range lines {
		if _, err := fmt.Fprintf(conn, "%s.%s %s %d\n", prefix, line.name, line.value, timestamp); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func (metrics *graphiteMetrics) prefix() string {
	return fmt.Sprintf("devtools.cdt.%s.%s.%s.%d", metrics.PkgName, metrics.CmdName, metrics.SubCmdName, metrics.UserPartition)
}
