package rowexport

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFreshnessCheck(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	at := func(model, schema string, age time.Duration) Observation {
		return Observation{Model: model, Schemas: []string{schema}, At: now.Add(-age)}
	}
	guard := &Freshness{Schemas: []string{"state.#Resource"}, MaxLag: 24 * time.Hour}

	cases := map[string]struct {
		observations []Observation
		want         string // "" is fresh
	}{
		"nothing collected": {nil, ""},
		"only the guarded side": {
			[]Observation{at("state", "state.#Resource", 90*24*time.Hour)}, ""},
		"within the limit": {
			[]Observation{at("state", "state.#Resource", 23*time.Hour), at("live", "live.#Host", 0)}, ""},
		"guarded side is newer": {
			[]Observation{at("state", "state.#Resource", 0), at("live", "live.#Host", 72*time.Hour)}, ""},
		"older than the limit": {
			[]Observation{at("state", "state.#Resource", 25*time.Hour), at("live", "live.#Host", 0)},
			"(model state, 2026-02-28T11:00:00Z) is 25h0m0s older than the newest other snapshot (model live, 2026-03-01T12:00:00Z): the limit is 24h0m0s"},
		"the newest of each side counts": {
			[]Observation{
				at("state", "state.#Resource", 72*time.Hour), at("state", "state.#Resource", time.Hour),
				at("live", "live.#Host", 96*time.Hour), at("live", "live.#Disk", 0),
			}, ""},
		"no snapshot of the guarded side": {
			[]Observation{at("live", "live.#Host", 0)},
			"no snapshot of state.#Resource exists, but model live has a snapshot of 2026-03-01T12:00:00Z"},
		"an observation with no schema is on neither side": {
			[]Observation{at("state", "state.#Resource", 48*time.Hour), {Model: "state", At: now}}, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			err := guard.Check(c.observations)
			if c.want == "" {
				require.NoError(t, err)
				return
			}
			var stale *StaleError
			require.ErrorAs(t, err, &stale)
			assert.Contains(t, stale.Reason, c.want)
		})
	}
}

func TestLoadFreshness(t *testing.T) {
	load := func(t *testing.T, freshness string) (map[string]Export, error) {
		dir := t.TempDir()
		writeDecl(t, dir, "x.cue", `exports: x: {query: "r", shape: {in: _, out: {}}, format: "json"`+freshness+`}`)
		return Load(dir)
	}

	exports, err := load(t, "")
	require.NoError(t, err)
	assert.Nil(t, exports["x"].Freshness)

	exports, err = load(t, `, freshness: {schemas: ["state.#Resource"]}`)
	require.NoError(t, err)
	assert.Equal(t, &Freshness{Schemas: []string{"state.#Resource"}, MaxLag: DefaultMaxLag}, exports["x"].Freshness)

	exports, err = load(t, `, freshness: {schemas: ["state.#Resource", "state.#Stack"], max_lag: "90m"}`)
	require.NoError(t, err)
	assert.Equal(t, 90*time.Minute, exports["x"].Freshness.MaxLag)
	assert.Len(t, exports["x"].Freshness.Schemas, 2)

	for freshness, want := range map[string]string{
		`{max_lag: "1h"}`:                           "schemas must name at least one schema",
		`{schemas: []}`:                             "schemas must name at least one schema",
		`{schemas: [" "]}`:                          "blank name",
		`{schemas: ["a.#B"], max_lag: "soon"}`:      "max_lag",
		`{schemas: ["a.#B"], max_lag: "-1h"}`:       "must not be negative",
		`{schemas: ["a.#B"], against: ["live.#X"]}`: `unknown field "against"`,
	} {
		_, err := load(t, ", freshness: "+freshness)
		require.Error(t, err, freshness)
		assert.Contains(t, err.Error(), want)
	}
}
