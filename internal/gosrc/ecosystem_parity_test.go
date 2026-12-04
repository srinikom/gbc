package gosrc_test

import (
	"time"

	"gbc/internal/gosrc"
	"gbc/internal/gotest"
)

// The ecosystem harness's test parity (M52 T11) runs gotest.Parity,
// which package gosrc's own tests cannot import (gotest imports gosrc).
func init() {
	gosrc.EcoTestParity = func(dir string) (map[string]gosrc.EcoTests, error) {
		res, err := gotest.Parity(dir, gotest.ParityOptions{Timeout: 5 * time.Minute, Short: true})
		if err != nil {
			return nil, err
		}
		out := map[string]gosrc.EcoTests{}
		for _, p := range res {
			out[p.Import] = gosrc.EcoTests{Kind: p.Kind, Diags: p.Diags, Diffs: p.Diffs}
		}
		return out, nil
	}
}
