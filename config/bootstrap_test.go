package config

import (
	"testing"

	"github.com/coroot/coroot/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	pricedProject   = "priced"
	unpricedProject = "unpriced"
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
			Name:               pricedProject,
			ApiKeys:            []db.ApiKey{{Key: pricedProject, Description: "default"}},
			CustomCloudPricing: &CustomCloudPricing{PerCPUCore: 0.0013, PerMemoryGb: 0.0006},
		},
		{
			Name:    unpricedProject,
			ApiKeys: []db.ApiKey{{Key: unpricedProject, Description: "default"}},
		},
	}}

	require.NoError(t, cfg.Bootstrap(database))
	assert.Equal(t, &db.CustomCloudPricing{PerCPUCore: 0.0013, PerMemoryGb: 0.0006, Readonly: true}, pricing(pricedProject))
	assert.True(t, pricing(unpricedProject).Default)
	assert.False(t, pricing(unpricedProject).Readonly)

	cfg.Projects[0].CustomCloudPricing = nil
	require.NoError(t, cfg.Bootstrap(database))
	assert.Equal(t, &db.CustomCloudPricing{PerCPUCore: 0.0013, PerMemoryGb: 0.0006}, pricing(pricedProject))
	assert.True(t, pricing(unpricedProject).Default)
}

func TestCustomCloudPricingValidate(t *testing.T) {
	require.NoError(t, (&CustomCloudPricing{PerCPUCore: 0.0013, PerMemoryGb: 0.0006}).Validate())
	require.Error(t, (&CustomCloudPricing{PerMemoryGb: 0.0006}).Validate())
	require.Error(t, (&CustomCloudPricing{PerCPUCore: 0.0013, PerMemoryGb: -1}).Validate())

	p := Project{
		Name:               pricedProject,
		ApiKeys:            []db.ApiKey{{Key: pricedProject, Description: "default"}},
		CustomCloudPricing: &CustomCloudPricing{PerCPUCore: 0.0013},
	}
	require.ErrorContains(t, p.Validate(), "invalid customCloudPricing: perMemoryGb must be greater than 0")
}
