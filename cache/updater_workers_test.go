package cache

import (
	"sync"
	"testing"

	"github.com/coroot/coroot/db"
	"github.com/stretchr/testify/require"
)

func TestExistingWorkersReceiveConfigurationWithoutRediscovery(t *testing.T) {
	workers := &sync.Map{}
	p := db.ProjectId("existing")
	workers.Store(p, &db.Project{Id: p, Name: "old"})
	updated := &db.Project{Id: p, Name: "updated"}
	// No Prometheus config is provided: rediscovery would fail and prevent the update.
	c := &Cache{}
	c.reconcileWorkers(workers, map[string]*db.Project{string(p): updated})
	actual, ok := workers.Load(p)
	require.True(t, ok)
	require.Same(t, updated, actual)
	c.reconcileWorkers(workers, map[string]*db.Project{})
	_, ok = workers.Load(p)
	require.False(t, ok)
}
