package config

import (
	"testing"

	"github.com/coroot/coroot/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBootstrapCustomCloudPricing(t *testing.T) {
	database, err := db.NewSqlite(t.TempDir(), false)
	require.NoError(t, err)
	require.NoError(t, database.Migrate())

	pricing := func(name string) *db.CustomCloudPricing {
		projects, err := database.GetProjects()
		require.NoError(t, err)
		for _, p := range projects {
			if p.Name == name {
				return p.Settings.CustomCloudPricing
			}
		}
		t.Fatalf("project %s not found", name)
		return nil
	}

	cfg := &Config{Projects: []Project{
		{
			Name:               "priced",
			ApiKeys:            []db.ApiKey{{Key: "priced", Description: "default"}},
			CustomCloudPricing: &CustomCloudPricing{PerCPUCore: 0.0013, PerMemoryGb: 0.0006},
		},
		{
			Name:    "unpriced",
			ApiKeys: []db.ApiKey{{Key: "unpriced", Description: "default"}},
		},
	}}

	require.NoError(t, cfg.Bootstrap(database))
	assert.Equal(t, &db.CustomCloudPricing{PerCPUCore: 0.0013, PerMemoryGb: 0.0006, Readonly: true}, pricing("priced"))
	assert.True(t, pricing("unpriced").Default)
	assert.False(t, pricing("unpriced").Readonly)

	cfg.Projects[0].CustomCloudPricing = nil
	require.NoError(t, cfg.Bootstrap(database))
	assert.Equal(t, &db.CustomCloudPricing{PerCPUCore: 0.0013, PerMemoryGb: 0.0006}, pricing("priced"))
	assert.True(t, pricing("unpriced").Default)
}

func TestCustomCloudPricingValidate(t *testing.T) {
	assert.NoError(t, (&CustomCloudPricing{PerCPUCore: 0.0013, PerMemoryGb: 0.0006}).Validate())
	assert.Error(t, (&CustomCloudPricing{PerMemoryGb: 0.0006}).Validate())
	assert.Error(t, (&CustomCloudPricing{PerCPUCore: 0.0013, PerMemoryGb: -1}).Validate())

	p := Project{
		Name:               "priced",
		ApiKeys:            []db.ApiKey{{Key: "priced", Description: "default"}},
		CustomCloudPricing: &CustomCloudPricing{PerCPUCore: 0.0013},
	}
	assert.ErrorContains(t, p.Validate(), "invalid customCloudPricing: perMemoryGb must be greater than 0")
}
