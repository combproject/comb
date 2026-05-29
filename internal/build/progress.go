package build

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/moby/buildkit/client"
)

// StreamDockerProgress reads BuildKit SolveStatus events and writes them as
// Docker-format JSON progress lines to w.
// Returns the first error seen in the status stream, or nil on success.
func StreamDockerProgress(statusCh <-chan *client.SolveStatus, w io.Writer) error {
	write := func(msg string) {
		b, _ := json.Marshal(map[string]string{"stream": msg})
		fmt.Fprintf(w, "%s\n", b)
	}

	seen := map[string]bool{}

	for status := range statusCh {
		for _, v := range status.Vertexes {
			if v.Error != "" {
				b, _ := json.Marshal(map[string]interface{}{
					"errorDetail": map[string]string{"message": v.Error},
					"error":       v.Error,
				})
				fmt.Fprintf(w, "%s\n", b)
				return fmt.Errorf("%s", v.Error)
			}
			if v.Completed != nil && !seen[v.Digest.String()] {
				seen[v.Digest.String()] = true
				cached := ""
				if v.Cached {
					cached = " (cached)"
				}
				write(fmt.Sprintf(" ---> %s%s\n", shortDigest(v.Digest.String()), cached))
			}
			if v.Started != nil && v.Completed == nil && !seen["start:"+v.Digest.String()] {
				seen["start:"+v.Digest.String()] = true
				write(fmt.Sprintf("Step: %s\n", v.Name))
			}
		}
		for _, log := range status.Logs {
			write(string(log.Data))
		}
	}
	return nil
}

func shortDigest(d string) string {
	if len(d) > 19 {
		return d[7:19]
	}
	return d
}
