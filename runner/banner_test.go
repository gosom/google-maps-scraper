//nolint:testpackage // Check banner formatting at fixed widths without a terminal.
package runner

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

func TestBanner(t *testing.T) {
	t.Parallel()

	for width := 20; width <= len(sponsorURL)+4; width++ {
		output := banner(width)
		require.Contains(t, output, sponsorURL)
		require.True(t, strings.HasSuffix(output, "╝\n"))

		for line := range strings.Lines(output) {
			require.Equal(t, width, ansi.StringWidth(strings.TrimSuffix(line, "\n")), "line %q", line)
		}

		if width >= len(sponsorURL)+4 {
			require.NotContains(t, output, "\x1b")
		}

		if width >= 40 {
			require.Contains(t, output, "║ Sponsored by Scrap.io")
		}
	}
}
